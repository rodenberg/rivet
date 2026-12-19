package scripting

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/google/uuid"

	"rivet/src/domain"
	"rivet/src/shared/interpolation"
)

// maximumSleep bounds bru.sleep and setTimeout; the script time limit
// usually comes first.
const maximumSleep = 5 * time.Minute

// nativeHost is the __host object the prelude builds on.
func (session *Session) nativeHost(request RequestData, runner RunnerData) map[string]any {
	host := session.host
	return map[string]any{
		"requestData": func() goja.Value { return session.fromJSON(request) },
		"runnerData":  func() goja.Value { return session.fromJSON(runner) },
		"getVariable": func(scope string, name string) goja.Value {
			if host.GetVariable == nil {
				return goja.Undefined()
			}
			value, found := host.GetVariable(scope, name)
			if !found {
				return goja.Undefined()
			}
			return session.fromJSON(value)
		},
		"setVariable": func(scope string, name string, value goja.Value) error {
			if host.SetVariable == nil {
				return nil
			}
			return host.SetVariable(scope, name, exportValue(value))
		},
		"hasVariable": func(scope string, name string) bool {
			if host.GetVariable == nil {
				return false
			}
			_, found := host.GetVariable(scope, name)
			return found
		},
		"deleteVariable": func(scope string, name string) {
			if host.DeleteVariable != nil {
				host.DeleteVariable(scope, name)
			}
		},
		"allVariables": func(scope string) goja.Value {
			if host.AllVariables == nil {
				return session.fromJSON(map[string]any{})
			}
			return session.fromJSON(host.AllVariables(scope))
		},
		"deleteAllVariables": func(scope string) {
			if host.DeleteAllVariables != nil {
				host.DeleteAllVariables(scope)
			}
		},
		"environmentName": func() string { return call(host.EnvironmentName) },
		"collectionName":  func() string { return call(host.CollectionName) },
		"collectionPath":  func() string { return call(host.CollectionPath) },
		"processEnvironment": func(name string) goja.Value {
			if host.ProcessEnvironment == nil {
				return goja.Undefined()
			}
			value := host.ProcessEnvironment(name)
			if value == "" {
				return goja.Undefined()
			}
			return session.vm.ToValue(value)
		},
		"interpolate": func(text string) string {
			if host.Interpolate == nil {
				return text
			}
			return host.Interpolate(text)
		},
		"sendRequest": func(options goja.Value) goja.Value {
			exported, _ := exportValue(options).(map[string]any)
			return session.async(func(ctx context.Context) (any, error) {
				if host.SendRequest == nil {
					return nil, errors.New("scripts may not send requests (see Settings, Scripts)")
				}
				return host.SendRequest(ctx, exported)
			})
		},
		"runRequest": func(requestPath string) goja.Value {
			return session.async(func(ctx context.Context) (any, error) {
				if host.RunRequest == nil {
					return nil, errors.New("scripts may not send requests (see Settings, Scripts)")
				}
				return host.RunRequest(ctx, requestPath)
			})
		},
		"sleep": func(milliseconds float64) goja.Value {
			duration := min(time.Duration(milliseconds)*time.Millisecond, maximumSleep)
			return session.async(func(ctx context.Context) (any, error) {
				timer := time.NewTimer(duration)
				defer timer.Stop()
				select {
				case <-timer.C:
					return nil, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			})
		},
		"oauthCredential": func(reference string) goja.Value {
			if host.OAuthCredential == nil {
				return goja.Undefined()
			}
			value := host.OAuthCredential(strings.TrimSuffix(strings.TrimPrefix(reference, "{{"), "}}"))
			if value == "" {
				return goja.Undefined()
			}
			return session.vm.ToValue(value)
		},
		"resetOAuth": func(identifier string) {
			if host.ResetOAuth != nil {
				host.ResetOAuth(identifier)
			}
		},
		"cookies": func(address string) goja.Value {
			if host.Cookies == nil {
				return session.fromJSON([]any{})
			}
			return session.fromJSON(host.Cookies(address))
		},
		"setCookie": func(address string, cookie goja.Value) error {
			if host.SetCookie == nil {
				return nil
			}
			exported, _ := exportValue(cookie).(map[string]any)
			return host.SetCookie(address, exported)
		},
		"deleteCookie": func(address string, name string) {
			if host.DeleteCookie != nil {
				host.DeleteCookie(address, name)
			}
		},
		"clearCookies": func(address string) {
			if host.ClearCookies != nil {
				host.ClearCookies(address)
			}
		},
		"log": func(level string, text string) {
			if host.Log != nil {
				host.Log(level, text, session.source+" "+phaseLabel(session.phase))
			}
		},
		"recordTest": func(name string, passed bool, message string, actual string) {
			session.tests = append(session.tests, domain.TestResult{
				Kind: domain.TestKindTest, Name: name, Passed: passed, Message: message, Actual: actual, Source: session.source,
			})
		},
		"setNextRequest": func(name goja.Value) {
			session.flow.NextRequestSet = true
			if name == nil || goja.IsNull(name) || goja.IsUndefined(name) {
				session.flow.NextRequest = nil
				return
			}
			next := name.String()
			session.flow.NextRequest = &next
		},
		"skipRequest":   func() { session.flow.Skip = true },
		"stopExecution": func() { session.flow.Stop = true },
	}
}

func call(function func() string) string {
	if function == nil {
		return ""
	}
	return function()
}

// async starts work outside the runtime and returns its promise. The
// result is handed back to the runtime's goroutine through the job queue.
func (session *Session) async(work func(ctx context.Context) (any, error)) goja.Value {
	promise, resolve, reject := session.vm.NewPromise()
	session.pending++
	go func() {
		value, err := work(session.ctx)
		session.jobs <- func() {
			if err != nil {
				_ = reject(session.vm.NewGoError(err))
				return
			}
			_ = resolve(session.fromJSON(value))
		}
	}()
	return session.vm.ToValue(promise)
}

// fromJSON turns a Go value into a plain, mutable JavaScript value.
func (session *Session) fromJSON(value any) goja.Value {
	if value == nil {
		return goja.Null()
	}
	switch typed := value.(type) {
	case string, bool, int, int64, float64:
		return session.vm.ToValue(typed)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return session.vm.ToValue(fmt.Sprint(value))
	}
	parse, _ := goja.AssertFunction(session.vm.Get("JSON").ToObject(session.vm).Get("parse"))
	parsed, err := parse(goja.Undefined(), session.vm.ToValue(string(encoded)))
	if err != nil {
		return session.vm.ToValue(string(encoded))
	}
	return parsed
}

// exportValue turns a JavaScript value into plain Go data.
func exportValue(value goja.Value) any {
	if value == nil || goja.IsUndefined(value) || goja.IsNull(value) {
		return nil
	}
	exported := value.Export()
	switch exported.(type) {
	case map[string]any, []any:
		// Round-trip through JSON so nested values are plain too.
		encoded, err := json.Marshal(exported)
		if err != nil {
			return exported
		}
		var plain any
		if json.Unmarshal(encoded, &plain) == nil {
			return plain
		}
	}
	return exported
}

// require loads a built-in library or a .js file of the collection.
func (session *Session) require(name string) (goja.Value, error) {
	if module, found := session.modules[name]; found {
		return module, nil
	}
	var module goja.Value
	var err error
	switch {
	case libraryFiles[name] != "":
		module, err = session.loadLibrary(name)
	case name == "uuid":
		module = session.vm.ToValue(map[string]any{
			"v4":       uuid.NewString,
			"validate": func(text string) bool { _, err := uuid.Parse(text); return err == nil },
		})
	case name == "nanoid":
		module = session.vm.ToValue(map[string]any{"nanoid": func(size goja.Value) string {
			length := 21
			if size != nil && !goja.IsUndefined(size) {
				length = int(size.ToInteger())
			}
			return interpolation.NanoID(length)
		}})
	case name == "jsonwebtoken":
		module = session.jsonWebToken()
	case name == "atob":
		module = session.vm.Get("atob")
	case name == "btoa":
		module = session.vm.Get("btoa")
	case isRelative(name):
		module, err = session.loadCollectionModule(name)
	default:
		return nil, fmt.Errorf("the module %q is not available in the sandbox. Scripts can require %s, and .js files of the collection", name, strings.Join(LibraryNames(), ", "))
	}
	if err != nil {
		return nil, err
	}
	session.modules[name] = module
	return module, nil
}

// loadLibrary runs an embedded CommonJS bundle.
func (session *Session) loadLibrary(name string) (goja.Value, error) {
	program, err := session.engine.program(libraryFiles[name], true)
	if err != nil {
		return nil, err
	}
	return session.runModule(program)
}

func (session *Session) runModule(program *goja.Program) (goja.Value, error) {
	factory, err := session.vm.RunProgram(program)
	if err != nil {
		return nil, err
	}
	function, ok := goja.AssertFunction(factory)
	if !ok {
		return nil, errors.New("the module did not load")
	}
	module := session.vm.NewObject()
	exports := session.vm.NewObject()
	_ = module.Set("exports", exports)
	if _, err := function(goja.Undefined(), module, exports, session.vm.Get("require")); err != nil {
		return nil, err
	}
	return module.Get("exports"), nil
}

// loadCollectionModule runs a .js file of the collection.
func (session *Session) loadCollectionModule(name string) (goja.Value, error) {
	if session.host.ReadModule == nil {
		return nil, fmt.Errorf("the module %s cannot be read", name)
	}
	cleaned := path.Clean("/" + name)
	if !strings.HasSuffix(cleaned, ".js") {
		cleaned += ".js"
	}
	source, err := session.host.ReadModule(strings.TrimPrefix(cleaned, "/"))
	if err != nil {
		return nil, err
	}
	program, err := goja.Compile(cleaned, wrapModule(source), false)
	if err != nil {
		return nil, err
	}
	return session.runModule(program)
}

func decodeBase64(text string) ([]byte, error) {
	trimmed := strings.TrimSpace(text)
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil {
		return decoded, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(trimmed, "="))
}

func encodeBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}
