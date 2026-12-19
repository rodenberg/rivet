// Package scripting runs the JavaScript of pre-request scripts,
// post-response scripts, tests and assertions in a sandbox: goja, a
// JavaScript engine written in Go. Scripts get Bruno's bru, req and res
// objects, Chai's expect and the Safe Mode libraries, and nothing else: no
// file system, no processes, and the network only through the app.
package scripting

import (
	"embed"
	"fmt"
	"strings"
	"sync"

	"github.com/dop251/goja"
)

//go:embed prelude.js shims/*.js libraries/*.js
var sources embed.FS

// libraryFiles maps the names scripts require to the embedded bundles.
var libraryFiles = map[string]string{
	"chai":      "libraries/chai.js",
	"lodash":    "libraries/lodash.js",
	"moment":    "libraries/moment.js",
	"crypto-js": "libraries/crypto-js.js",
	"tv4":       "libraries/tv4.js",
	"ajv":       "libraries/ajv.js",
	"axios":     "shims/axios.js",
}

// Engine compiles the prelude and the libraries once and hands out a fresh
// runtime per send.
type Engine struct {
	mutex    sync.Mutex
	programs map[string]*goja.Program
}

// NewEngine returns an engine.
func NewEngine() *Engine {
	return &Engine{programs: map[string]*goja.Program{}}
}

// program returns a compiled file. Libraries are wrapped as CommonJS
// modules: a function of (module, exports, require).
func (engine *Engine) program(file string, module bool) (*goja.Program, error) {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	if compiled, found := engine.programs[file]; found {
		return compiled, nil
	}
	source, err := sources.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", file, err)
	}
	text := string(source)
	if module {
		text = wrapModule(text)
	}
	compiled, err := goja.Compile(file, text, false)
	if err != nil {
		return nil, fmt.Errorf("compiling %s: %w", file, err)
	}
	engine.programs[file] = compiled
	return compiled, nil
}

// wrapModule turns a CommonJS file into a function expression.
func wrapModule(source string) string {
	return "(function (module, exports, require) {" + source + "\n})"
}

// LibraryNames lists what require() offers besides collection files.
func LibraryNames() []string {
	return []string{"chai", "lodash", "moment", "crypto-js", "tv4", "ajv", "axios", "uuid", "nanoid", "jsonwebtoken", "atob", "btoa"}
}

// isRelative tells a collection file from a library name.
func isRelative(name string) bool {
	return strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/")
}
