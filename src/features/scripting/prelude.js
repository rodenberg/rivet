// The script API: bru, req, res, test, expect, console and require, with
// the names of Bruno 4.4's JavaScript reference. It is built on the native
// object __host, which the Go side provides for each send.
(function (global, host) {
  'use strict';

  function unsupported(name, reason) {
    return function () {
      throw new Error(name + ' is not available in Rivet' + (reason ? ': ' + reason : '.'));
    };
  }

  function isObject(value) {
    return value !== null && typeof value === 'object';
  }

  function clone(value) {
    return value === undefined ? undefined : JSON.parse(JSON.stringify(value));
  }

  // ---------------------------------------------------------------- headers

  // HeaderList is the Postman-style list behind req.headerList and
  // res.headerList.
  function HeaderList(rows, readOnly, onChange) {
    this._rows = rows;
    this._readOnly = readOnly;
    this._onChange = onChange || function () {};
  }
  HeaderList.prototype = {
    _find: function (name) {
      var lower = String(name).toLowerCase();
      for (var index = 0; index < this._rows.length; index++) {
        if (this._rows[index].name.toLowerCase() === lower) return index;
      }
      return -1;
    },
    _guard: function () {
      if (this._readOnly) throw new Error('The response headers cannot be changed.');
    },
    get: function (name) {
      var index = this._find(name);
      return index < 0 ? undefined : this._rows[index].value;
    },
    one: function (name) {
      var index = this._find(name);
      return index < 0 ? undefined : { key: this._rows[index].name, value: this._rows[index].value };
    },
    all: function () {
      return this._rows.map(function (row) { return { key: row.name, value: row.value }; });
    },
    count: function () { return this._rows.length; },
    has: function (name, value) {
      var index = this._find(name);
      return index >= 0 && (value === undefined || this._rows[index].value === value);
    },
    find: function (predicate) {
      return this.all().find(typeof predicate === 'function' ? predicate : function (item) { return item.key.toLowerCase() === String(predicate).toLowerCase(); });
    },
    filter: function (predicate) { return this.all().filter(predicate); },
    indexOf: function (item) {
      return this._find(isObject(item) ? item.key : item);
    },
    each: function (iterator) { this.all().forEach(iterator); },
    map: function (iterator) { return this.all().map(iterator); },
    reduce: function (iterator, initial) { return this.all().reduce(iterator, initial); },
    toObject: function () {
      var result = {};
      this._rows.forEach(function (row) { result[row.name.toLowerCase()] = row.value; });
      return result;
    },
    toString: function () {
      return this._rows.map(function (row) { return row.name + ': ' + row.value; }).join('\n');
    },
    toJSON: function () { return this.all(); },
    add: function (item) {
      this._guard();
      this._rows.push({ name: item.key, value: String(item.value) });
      this._onChange();
    },
    upsert: function (item) {
      this._guard();
      var index = this._find(item.key);
      if (index < 0) this._rows.push({ name: item.key, value: String(item.value) });
      else this._rows[index].value = String(item.value);
      this._onChange();
    },
    remove: function (predicate) {
      this._guard();
      var match = typeof predicate === 'function'
        ? function (row) { return predicate({ key: row.name, value: row.value }); }
        : function (row) { return row.name.toLowerCase() === String(isObject(predicate) ? predicate.key : predicate).toLowerCase(); };
      for (var index = this._rows.length - 1; index >= 0; index--) {
        if (match(this._rows[index])) this._rows.splice(index, 1);
      }
      this._onChange();
    },
    clear: function () {
      this._guard();
      this._rows.length = 0;
      this._onChange();
    },
    populate: function (items) {
      this._guard();
      var self = this;
      (items || []).forEach(function (item) { self._rows.push({ name: item.key, value: String(item.value) }); });
      this._onChange();
    },
    repopulate: function (items) {
      this._guard();
      this._rows.length = 0;
      this.populate(items);
    },
    assimilate: function (source) {
      this._guard();
      var self = this;
      var items = Array.isArray(source) ? source : Object.keys(source || {}).map(function (key) { return { key: key, value: source[key] }; });
      items.forEach(function (item) { self.upsert(item); });
    },
  };

  // ---------------------------------------------------------------- request

  var requestData = host.requestData();

  function headerIndex(name) {
    var lower = String(name).toLowerCase();
    for (var index = 0; index < requestData.headers.length; index++) {
      if (requestData.headers[index].name.toLowerCase() === lower) return index;
    }
    return -1;
  }

  function parseURL(address) {
    var match = /^([a-z][a-z0-9+.-]*:)?(\/\/([^/?#]*))?([^?#]*)(\?[^#]*)?(#.*)?$/i.exec(address || '') || [];
    return { protocol: match[1] || '', host: match[3] || '', path: match[4] || '', query: match[5] ? match[5].slice(1) : '' };
  }

  var req = {
    getUrl: function () { return requestData.url; },
    setUrl: function (url) { requestData.url = String(url); },
    getHost: function () { return parseURL(requestData.url).host; },
    getPath: function () { return parseURL(requestData.url).path; },
    getQueryString: function () { return parseURL(requestData.url).query; },
    getPathParams: function () {
      var result = {};
      (requestData.pathParams || []).forEach(function (parameter) { result[parameter.name] = parameter.value; });
      return result;
    },
    getMethod: function () { return requestData.method; },
    setMethod: function (method) { requestData.method = String(method).toUpperCase(); },
    getName: function () { return requestData.name; },
    getAuthMode: function () { return requestData.authMode; },
    getTags: function () { return (requestData.tags || []).slice(); },
    getHeader: function (name) {
      var index = headerIndex(name);
      return index < 0 ? undefined : requestData.headers[index].value;
    },
    getHeaders: function () {
      var result = {};
      requestData.headers.forEach(function (header) { result[header.name] = header.value; });
      return result;
    },
    setHeader: function (name, value) {
      var index = headerIndex(name);
      if (index < 0) requestData.headers.push({ name: String(name), value: String(value) });
      else requestData.headers[index].value = String(value);
    },
    setHeaders: function (headers) {
      Object.keys(headers || {}).forEach(function (name) { req.setHeader(name, headers[name]); });
    },
    deleteHeader: function (name) {
      var lower = String(name).toLowerCase();
      requestData.headers = requestData.headers.filter(function (header) { return header.name.toLowerCase() !== lower; });
      req.headerList._rows = requestData.headers;
    },
    deleteHeaders: function (names) { (names || []).forEach(req.deleteHeader); },
    getBody: function (options) {
      if (options && options.raw) return requestData.body;
      if (requestData.bodyType === 'json') {
        try { return JSON.parse(requestData.body); } catch (error) { return requestData.body; }
      }
      if (requestData.bodyType === 'form-urlencoded' || requestData.bodyType === 'multipart-form') {
        var form = {};
        (requestData.form || []).forEach(function (field) { form[field.name] = field.value; });
        return form;
      }
      return requestData.body;
    },
    setBody: function (body) {
      if (isObject(body) && (requestData.bodyType === 'form-urlencoded' || requestData.bodyType === 'multipart-form')) {
        requestData.form = Object.keys(body).map(function (name) { return { name: name, value: String(body[name]) }; });
        return;
      }
      requestData.body = typeof body === 'string' ? body : JSON.stringify(body);
      if (requestData.bodyType === 'none' || !requestData.bodyType) requestData.bodyType = isObject(body) ? 'json' : 'text';
    },
    setTimeout: function (milliseconds) { requestData.timeout = Number(milliseconds); },
    getTimeout: function () { return requestData.timeout; },
    setMaxRedirects: function (count) { requestData.maxRedirects = Number(count); },
    getExecutionMode: function () { return requestData.executionMode; },
    disableParsingResponseJson: function () { requestData.parseResponseJson = false; },
    onFail: unsupported('req.onFail', 'it needs Developer Mode in Bruno'),
  };
  Object.defineProperty(req, 'url', { get: req.getUrl, set: req.setUrl, enumerable: true });
  Object.defineProperty(req, 'method', { get: req.getMethod, set: req.setMethod, enumerable: true });
  Object.defineProperty(req, 'headers', { get: req.getHeaders, enumerable: true });
  Object.defineProperty(req, 'body', { get: req.getBody, set: req.setBody, enumerable: true });
  Object.defineProperty(req, 'timeout', { get: req.getTimeout, set: req.setTimeout, enumerable: true });
  req.headerList = new HeaderList(requestData.headers, false);

  // ---------------------------------------------------------------- response query

  // query reaches into a body: "a.b[0]", "..amount" (deep search) and
  // "items[?]" with a filter function or object.
  function query(data, path, filter) {
    if (path === undefined || path === null || path === '') return data;
    var steps = [];
    var pattern = /(\.\.|\.)?([^.[\]]+)?(\[([^\]]*)\])?/g;
    var text = String(path);
    var match;
    while ((match = pattern.exec(text)) !== null && match[0] !== '') {
      steps.push({ deep: match[1] === '..', key: match[2], index: match[4] });
    }
    var many = false;
    var values = [data];
    steps.forEach(function (step) {
      var next = [];
      values.forEach(function (value) {
        if (step.key !== undefined) {
          if (step.deep) {
            many = true;
            collect(value, step.key, next);
          } else if (isObject(value)) {
            if (Array.isArray(value) && isNaN(Number(step.key))) {
              value.forEach(function (item) { if (isObject(item) && step.key in item) next.push(item[step.key]); });
              many = true;
            } else if (step.key in value) {
              next.push(value[step.key]);
            }
          }
        } else {
          next.push(value);
        }
      });
      if (step.index !== undefined) {
        var indexed = [];
        next.forEach(function (value) {
          if (!Array.isArray(value)) return;
          if (step.index === '?' || step.index === '*') {
            many = true;
            value.forEach(function (item) { if (step.index === '*' || matches(item, filter)) indexed.push(item); });
          } else {
            var position = Number(step.index);
            if (position < 0) position = value.length + position;
            if (position in value) indexed.push(value[position]);
          }
        });
        next = indexed;
      }
      values = next;
    });
    if (many) return values;
    return values.length ? values[0] : undefined;
  }

  function collect(value, key, into) {
    if (!isObject(value)) return;
    if (!Array.isArray(value) && key in value) into.push(value[key]);
    (Array.isArray(value) ? value : Object.keys(value).map(function (name) { return value[name]; })).forEach(function (child) {
      collect(child, key, into);
    });
  }

  function matches(item, filter) {
    if (filter === undefined) return true;
    if (typeof filter === 'function') return !!filter(item);
    if (!isObject(item) || !isObject(filter)) return item === filter;
    return Object.keys(filter).every(function (key) { return deepEqual(item[key], filter[key]); });
  }

  function deepEqual(left, right) {
    if (left === right) return true;
    if (!isObject(left) || !isObject(right)) return false;
    var leftKeys = Object.keys(left);
    var rightKeys = Object.keys(right);
    if (leftKeys.length !== rightKeys.length) return false;
    return leftKeys.every(function (key) { return deepEqual(left[key], right[key]); });
  }

  // ---------------------------------------------------------------- response

  var responseData = null;
  var res = function (path, filter) { return query(res.body, path, filter); };

  function setResponse(data) {
    responseData = data;
    var body = data.text;
    if (data.json !== undefined && requestData.parseResponseJson !== false) body = data.json;
    res.status = data.status;
    res.statusText = data.statusText;
    res.headers = {};
    data.headers.forEach(function (header) {
      var name = header.name.toLowerCase();
      res.headers[name] = res.headers[name] === undefined ? header.value : res.headers[name] + ', ' + header.value;
    });
    res.body = body;
    res.responseTime = data.responseTime;
    res.url = data.url;
    res.headerList = new HeaderList(data.headers.slice(), true);
  }

  res.getStatus = function () { return res.status; };
  res.getStatusText = function () { return res.statusText; };
  res.getHeader = function (name) { return res.headers[String(name).toLowerCase()]; };
  res.getHeaders = function () { return res.headers; };
  res.getBody = function () { return res.body; };
  res.setBody = function (body) { res.body = body; };
  res.getUrl = function () { return res.url; };
  res.getResponseTime = function () { return res.responseTime; };
  res.getSize = function () {
    return { header: responseData ? responseData.headersSize : 0, body: responseData ? responseData.bodySize : 0, total: responseData ? responseData.headersSize + responseData.bodySize : 0 };
  };

  // ---------------------------------------------------------------- cookies

  function cookieList() {
    return host.cookies(requestData.url) || [];
  }

  function cookieMatch(predicate) {
    return typeof predicate === 'function' ? predicate : function (cookie) { return cookie.name === predicate; };
  }

  var cookies = {
    get: function (name) {
      var found = cookieList().find(cookieMatch(name));
      return found ? found.value : undefined;
    },
    has: function (name, value) {
      var found = cookieList().find(cookieMatch(name));
      return !!found && (value === undefined || found.value === value);
    },
    one: function (name) { return cookieList().find(cookieMatch(name)); },
    all: function () { return cookieList(); },
    count: function () { return cookieList().length; },
    idx: function (index) { return cookieList()[index]; },
    indexOf: function (name) { return cookieList().findIndex(cookieMatch(isObject(name) ? name.name : name)); },
    toObject: function () {
      var result = {};
      cookieList().forEach(function (cookie) { result[cookie.name] = cookie.value; });
      return result;
    },
    toString: function () { return cookieList().map(function (cookie) { return cookie.name + '=' + cookie.value; }).join('; '); },
    each: function (iterator) { cookieList().forEach(iterator); },
    find: function (predicate) { return cookieList().find(cookieMatch(predicate)); },
    filter: function (predicate) { return cookieList().filter(cookieMatch(predicate)); },
    map: function (iterator) { return cookieList().map(iterator); },
    reduce: function (iterator, initial) { return cookieList().reduce(iterator, initial); },
    add: function (cookie) { host.setCookie(requestData.url, cookie); },
    upsert: function (cookie) { host.setCookie(requestData.url, cookie); },
    remove: function (name) { host.deleteCookie(requestData.url, isObject(name) ? name.name : name); },
    delete: function (name) { host.deleteCookie(requestData.url, isObject(name) ? name.name : name); },
    clear: function () { host.clearCookies(requestData.url); },
    jar: function () {
      return {
        setCookie: function (url, name, value) {
          var cookie = isObject(name) ? name : { name: name, value: value };
          return Promise.resolve(host.setCookie(url, cookie));
        },
        setCookies: function (url, list) {
          (list || []).forEach(function (cookie) { host.setCookie(url, cookie); });
          return Promise.resolve();
        },
        getCookie: function (url, name) {
          return Promise.resolve((host.cookies(url) || []).find(function (cookie) { return cookie.name === name; }) || null);
        },
        hasCookie: function (url, name) {
          return Promise.resolve((host.cookies(url) || []).some(function (cookie) { return cookie.name === name; }));
        },
        getCookies: function (url) { return Promise.resolve(host.cookies(url) || []); },
        deleteCookie: function (url, name) { return Promise.resolve(host.deleteCookie(url, name)); },
        deleteCookies: function (url) { return Promise.resolve(host.clearCookies(url)); },
        clear: function () { return Promise.resolve(host.clearCookies('')); },
      };
    },
  };

  // ---------------------------------------------------------------- bru

  var testResults = [];
  var assertionResults = [];
  var runnerData = host.runnerData();

  function variableAccess(scope) {
    return {
      get: function (name) { return host.getVariable(scope, String(name)); },
      set: function (name, value) {
        if (!/^[A-Za-z0-9_.\-]+$/.test(String(name))) {
          throw new Error('Variable names may contain only letters, digits, "_", "-" and ".", and "' + name + '" does not.');
        }
        host.setVariable(scope, String(name), value === undefined ? null : value);
      },
      has: function (name) { return host.hasVariable(scope, String(name)); },
      remove: function (name) { host.deleteVariable(scope, String(name)); },
      all: function () { return host.allVariables(scope); },
      removeAll: function () { host.deleteAllVariables(scope); },
    };
  }

  var runtime = variableAccess('runtime');
  var environment = variableAccess('environment');
  var globals = variableAccess('global');
  var collectionScope = variableAccess('collection');

  var iterationData = {
    has: function (name) { return Object.prototype.hasOwnProperty.call(runnerData.iterationData, name); },
    get: function (name) { return runnerData.iterationData[name]; },
    toObject: function () { return clone(runnerData.iterationData); },
    stringify: function () { return JSON.stringify(runnerData.iterationData); },
    unset: function (name) { delete runnerData.iterationData[name]; },
  };

  var bru = {
    getEnvName: function () { return host.environmentName(); },
    getEnvVar: environment.get,
    setEnvVar: environment.set,
    hasEnvVar: environment.has,
    deleteEnvVar: environment.remove,
    getAllEnvVars: environment.all,
    deleteAllEnvVars: environment.removeAll,
    getGlobalEnvVar: globals.get,
    setGlobalEnvVar: globals.set,
    hasGlobalEnvVar: globals.has,
    deleteGlobalEnvVar: globals.remove,
    getAllGlobalEnvVars: globals.all,
    deleteAllGlobalEnvVars: globals.removeAll,
    getVar: runtime.get,
    setVar: runtime.set,
    hasVar: runtime.has,
    deleteVar: runtime.remove,
    deleteAllVars: runtime.removeAll,
    getAllVars: runtime.all,
    getCollectionVar: collectionScope.get,
    setCollectionVar: collectionScope.set,
    hasCollectionVar: collectionScope.has,
    deleteCollectionVar: collectionScope.remove,
    deleteAllCollectionVars: collectionScope.removeAll,
    getCollectionName: function () { return host.collectionName(); },
    getFolderVar: function (name) { return host.getVariable('folder', String(name)); },
    getRequestVar: function (name) { return host.getVariable('request', String(name)); },
    getProcessEnv: function (name) { return host.processEnvironment(String(name)); },
    getOauth2CredentialVar: function (reference) { return host.oauthCredential(String(reference)); },
    resetOauth2Credential: function (identifier) { host.resetOAuth(String(identifier)); },
    setNextRequest: function (name) { host.setNextRequest(name === null || name === undefined ? null : String(name)); },
    runner: {
      setNextRequest: function (name) { host.setNextRequest(name === null || name === undefined ? null : String(name)); },
      skipRequest: function () { host.skipRequest(); },
      stopExecution: function () { host.stopExecution(); },
      iterationData: iterationData,
      iterationIndex: runnerData.iterationIndex,
      totalIterations: runnerData.totalIterations,
    },
    sendRequest: function (options, callback) {
      var promise = host.sendRequest(typeof options === 'string' ? { url: options, method: 'GET' } : options);
      if (typeof callback === 'function') {
        return promise.then(function (response) { callback(null, response); return response; }, function (error) { callback(error, null); });
      }
      return promise;
    },
    runRequest: function (path) { return host.runRequest(String(path)); },
    sleep: function (milliseconds) { return host.sleep(Number(milliseconds) || 0); },
    interpolate: function (value) {
      if (isObject(value)) return JSON.parse(host.interpolate(JSON.stringify(value)));
      return host.interpolate(String(value));
    },
    cwd: function () { return host.collectionPath(); },
    isSafeMode: function () { return true; },
    getTestResults: function () { return summarise(testResults); },
    getAssertionResults: function () { return summarise(assertionResults); },
    getRequestName: function () { return requestData.name; },
    cookies: cookies,
    getSecretVar: unsupported('bru.getSecretVar', 'secret managers are not supported; use a secret environment variable'),
    visualize: unsupported('bru.visualize'),
  };

  function summarise(results) {
    var passed = results.filter(function (result) { return result.status === 'pass'; }).length;
    return { summary: { total: results.length, passed: passed, failed: results.length - passed }, results: clone(results) };
  }

  // ---------------------------------------------------------------- test and expect

  var chaiInstance = null;

  function chai() {
    if (chaiInstance) return chaiInstance;
    chaiInstance = global.require('chai');
    chaiInstance.use(function (chaiLibrary, utils) {
      chaiLibrary.Assertion.addMethod('jsonBody', function (path, value) {
        var subject = this._obj;
        var body = subject && typeof subject.getBody === 'function' ? subject.getBody() : subject;
        if (arguments.length === 0) {
          this.assert(isObject(body), 'expected #{this} to have a JSON body', 'expected #{this} not to have a JSON body');
          return;
        }
        if (typeof path !== 'string') {
          new chaiLibrary.Assertion(body).to.deep.equal(path);
          return;
        }
        var actual = query(body, path);
        if (arguments.length === 1) {
          this.assert(actual !== undefined, 'expected the body to have ' + path, 'expected the body not to have ' + path);
        } else {
          new chaiLibrary.Assertion(actual).to.deep.equal(value);
        }
      });
      chaiLibrary.Assertion.addMethod('jsonSchema', function (schema, options) {
        var subject = this._obj;
        var body = subject && typeof subject.getBody === 'function' ? subject.getBody() : subject;
        var Ajv = global.require('ajv');
        Ajv = Ajv.default || Ajv;
        var validate = new Ajv(Object.assign({ allErrors: true, strict: false }, options || {})).compile(schema);
        var valid = validate(body);
        var errors = (validate.errors || []).map(function (error) { return (error.instancePath || '/') + ' ' + error.message; }).join('; ');
        this.assert(valid, 'expected the body to match the schema: ' + errors, 'expected the body not to match the schema');
      });
    });
    return chaiInstance;
  }

  function expect(value, message) {
    return chai().expect(value, message);
  }

  function errorMessage(error) {
    if (error === undefined || error === null) return 'Failed';
    if (typeof error === 'string') return error;
    return error.message || String(error);
  }

  function test(name, callback) {
    var record = function (error) {
      var result = { description: String(name), status: error ? 'fail' : 'pass', error: error ? errorMessage(error) : undefined };
      if (error && error.actual !== undefined) {
        try { result.actual = typeof error.actual === 'string' ? error.actual : JSON.stringify(error.actual); } catch (ignored) { result.actual = String(error.actual); }
      }
      testResults.push(result);
      host.recordTest(result.description, !error, result.error || '', result.actual || '');
    };
    try {
      var outcome = callback();
      if (outcome && typeof outcome.then === 'function') {
        return outcome.then(function () { record(null); }, function (error) { record(error || new Error('Rejected')); });
      }
      record(null);
    } catch (error) {
      record(error);
    }
    return Promise.resolve();
  }

  // ---------------------------------------------------------------- assertions

  var noValue = {
    isEmpty: true, isNotEmpty: true, isNull: true, isUndefined: true, isDefined: true, isTruthy: true, isFalsy: true,
    isJson: true, isNumber: true, isString: true, isBoolean: true, isArray: true,
  };

  // parseValue reads an assertion value the way Bruno does: numbers,
  // booleans, null, quoted strings, otherwise the text itself.
  function parseValue(text) {
    if (text === undefined || text === null) return text;
    var trimmed = String(text).trim();
    if (trimmed === 'true') return true;
    if (trimmed === 'false') return false;
    if (trimmed === 'null') return null;
    if (trimmed === 'undefined') return undefined;
    if (trimmed !== '' && !isNaN(Number(trimmed))) return Number(trimmed);
    if (/^(["']).*\1$/.test(trimmed)) return trimmed.slice(1, -1);
    if (/^[[{]/.test(trimmed)) {
      try { return JSON.parse(trimmed); } catch (error) { return trimmed; }
    }
    return trimmed;
  }

  function sameValue(actual, expected) {
    if (typeof actual === 'number' || typeof expected === 'number') {
      if (actual !== null && expected !== null && actual !== '' && expected !== '' && !isNaN(Number(actual)) && !isNaN(Number(expected))) {
        return Number(actual) === Number(expected);
      }
    }
    if (isObject(actual) || isObject(expected)) return deepEqual(actual, expected);
    return String(actual) === String(expected);
  }

  function evaluate(expression) {
    var trimmed = String(expression).trim();
    var simple = /^res\.(status|statusText|responseTime|url)$/.exec(trimmed);
    if (simple) return res[simple[1]];
    // res.headers.content-type and res.headers['Content-Type'] read the
    // header case-insensitively.
    var header = /^res\.headers(?:\.([^[\]]+)|(\[["'][^"']+["']\]))$/.exec(trimmed);
    if (header) return res.headers[(header[1] || header[2]).toLowerCase().replace(/^\[["']|["']\]$/g, '')];
    var body = /^res\.body((\.|\[).*)?$/.exec(trimmed);
    if (body && !/[()+\-*/<>=!&|?]/.test(trimmed)) return query(res.body, (body[1] || '').replace(/^\./, ''));
    /* eslint-disable no-new-func */
    return new Function('res', 'req', 'bru', '"use strict"; return (' + trimmed + ');')(res, req, bru);
  }

  function describe(value) {
    if (value === undefined) return 'undefined';
    if (typeof value === 'string') return value;
    try { return JSON.stringify(value); } catch (error) { return String(value); }
  }

  function assert(expression, operator, valueText) {
    var actual;
    try {
      actual = evaluate(expression);
    } catch (error) {
      return { passed: false, actual: '', message: errorMessage(error) };
    }
    var expected = noValue[operator] ? undefined : parseValue(valueText);
    var passed;
    switch (operator) {
      case 'eq': passed = sameValue(actual, expected); break;
      case 'neq': passed = !sameValue(actual, expected); break;
      case 'gt': passed = Number(actual) > Number(expected); break;
      case 'gte': passed = Number(actual) >= Number(expected); break;
      case 'lt': passed = Number(actual) < Number(expected); break;
      case 'lte': passed = Number(actual) <= Number(expected); break;
      case 'in':
      case 'notIn': {
        var list = Array.isArray(expected) ? expected : String(valueText).split(',').map(function (item) { return parseValue(item); });
        var found = list.some(function (item) { return sameValue(actual, item); });
        passed = operator === 'in' ? found : !found;
        break;
      }
      case 'contains':
      case 'notContains': {
        var contained = Array.isArray(actual)
          ? actual.some(function (item) { return sameValue(item, expected); })
          : String(actual).indexOf(String(expected)) >= 0;
        passed = operator === 'contains' ? contained : !contained;
        break;
      }
      case 'length': passed = actual !== null && actual !== undefined && actual.length === Number(expected); break;
      case 'matches':
      case 'notMatches': {
        var matched = new RegExp(String(valueText).trim()).test(String(actual));
        passed = operator === 'matches' ? matched : !matched;
        break;
      }
      case 'startsWith': passed = String(actual).indexOf(String(expected)) === 0; break;
      case 'endsWith': {
        var suffix = String(expected);
        passed = String(actual).slice(-suffix.length) === suffix;
        break;
      }
      case 'between': {
        var bounds = String(valueText).split(',').map(function (item) { return Number(item.trim()); });
        passed = Number(actual) >= bounds[0] && Number(actual) <= bounds[1];
        break;
      }
      case 'isEmpty': passed = isEmptyValue(actual); break;
      case 'isNotEmpty': passed = !isEmptyValue(actual); break;
      case 'isNull': passed = actual === null; break;
      case 'isUndefined': passed = actual === undefined; break;
      case 'isDefined': passed = actual !== undefined; break;
      case 'isTruthy': passed = !!actual; break;
      case 'isFalsy': passed = !actual; break;
      case 'isJson': passed = isObject(actual); break;
      case 'isNumber': passed = typeof actual === 'number'; break;
      case 'isString': passed = typeof actual === 'string'; break;
      case 'isBoolean': passed = typeof actual === 'boolean'; break;
      case 'isArray': passed = Array.isArray(actual); break;
      default:
        return { passed: false, actual: describe(actual), message: 'Unknown operator ' + operator };
    }
    var result = { passed: !!passed, actual: describe(actual), message: passed ? '' : 'expected ' + expression + ' ' + operator + (noValue[operator] ? '' : ' ' + valueText) };
    assertionResults.push({ description: expression + ' ' + operator + (noValue[operator] ? '' : ' ' + valueText), status: passed ? 'pass' : 'fail', error: result.message || undefined });
    return result;
  }

  function isEmptyValue(value) {
    if (value === null || value === undefined || value === '') return true;
    if (Array.isArray(value)) return value.length === 0;
    if (isObject(value)) return Object.keys(value).length === 0;
    return false;
  }

  // ---------------------------------------------------------------- console and timers

  function format(values) {
    return Array.prototype.map.call(values, function (value) {
      if (typeof value === 'string') return value;
      if (value instanceof Error) return value.stack || value.message;
      try { return JSON.stringify(value, null, 2); } catch (error) { return String(value); }
    }).join(' ');
  }

  var console = {
    log: function () { host.log('log', format(arguments)); },
    info: function () { host.log('info', format(arguments)); },
    warn: function () { host.log('warn', format(arguments)); },
    error: function () { host.log('error', format(arguments)); },
    debug: function () { host.log('log', format(arguments)); },
  };

  var timers = {};
  var nextTimer = 1;
  function setTimeout(callback, delay) {
    var identifier = nextTimer++;
    var args = Array.prototype.slice.call(arguments, 2);
    timers[identifier] = true;
    host.sleep(Number(delay) || 0).then(function () {
      if (!timers[identifier]) return;
      delete timers[identifier];
      callback.apply(null, args);
    });
    return identifier;
  }
  function clearTimeout(identifier) { delete timers[identifier]; }

  // ---------------------------------------------------------------- export

  global.req = req;
  global.res = res;
  global.bru = bru;
  global.test = test;
  global.expect = expect;
  global.console = console;
  global.setTimeout = setTimeout;
  global.clearTimeout = clearTimeout;
  global.__rivet = {
    setResponse: setResponse,
    requestData: function () { return requestData; },
    assert: assert,
    evaluate: evaluate,
    query: query,
  };
})(this, __host);
