// A small axios that goes through Rivet's own HTTP engine (bru.sendRequest),
// so the proxy, certificates and the Timeline apply to it.
var methods = ['get', 'delete', 'head', 'options'];
var methodsWithData = ['post', 'put', 'patch'];

function merge(base, extra) {
  var result = {};
  [base || {}, extra || {}].forEach(function (source) {
    Object.keys(source).forEach(function (key) { result[key] = source[key]; });
  });
  return result;
}

function create(defaults) {
  defaults = defaults || {};
  function axios(configuration, extra) {
    if (typeof configuration === 'string') configuration = merge(extra, { url: configuration });
    configuration = merge(defaults, configuration);
    if (defaults.headers || configuration.headers) configuration.headers = merge(defaults.headers, configuration.headers);
    var url = configuration.url || '';
    if (configuration.baseURL && !/^[a-z]+:\/\//i.test(url)) {
      url = configuration.baseURL.replace(/\/+$/, '') + '/' + url.replace(/^\/+/, '');
    }
    if (configuration.params) {
      var query = Object.keys(configuration.params).map(function (key) {
        return encodeURIComponent(key) + '=' + encodeURIComponent(configuration.params[key]);
      }).join('&');
      if (query) url += (url.indexOf('?') >= 0 ? '&' : '?') + query;
    }
    return bru.sendRequest({
      url: url,
      method: (configuration.method || 'get').toUpperCase(),
      headers: configuration.headers || {},
      data: configuration.data,
      timeout: configuration.timeout,
    }).then(function (response) {
      var validate = configuration.validateStatus || function (status) { return status >= 200 && status < 300; };
      response.config = configuration;
      if (!validate(response.status)) {
        var error = new Error('Request failed with status code ' + response.status);
        error.response = response;
        error.config = configuration;
        throw error;
      }
      return response;
    });
  }
  methods.forEach(function (method) {
    axios[method] = function (url, configuration) { return axios(merge(configuration, { url: url, method: method })); };
  });
  methodsWithData.forEach(function (method) {
    axios[method] = function (url, data, configuration) { return axios(merge(configuration, { url: url, method: method, data: data })); };
  });
  axios.request = function (configuration) { return axios(configuration); };
  axios.create = function (extra) { return create(merge(defaults, extra)); };
  axios.defaults = defaults;
  axios.default = axios;
  return axios;
}

module.exports = create({});
