package importing

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"rivet/src/domain"
)

func itoa(value int) string {
	return strconv.Itoa(value)
}

// Imported is a collection read from another format, ready to write.
type Imported struct {
	Format       string                `json:"format"`
	Name         string                `json:"name"`
	Collection   ImportedDefaults      `json:"collection"`
	Items        []ImportedItem        `json:"items"`
	Environments []ImportedEnvironment `json:"environments"`
	Notes        []string              `json:"notes"`
	Translated   int                   `json:"translated"`
	Unsupported  map[string]int        `json:"unsupported"`
}

// ImportedDefaults are what an imported collection or folder hands down.
type ImportedDefaults = domain.Defaults

// ImportedItem is a folder or a request of an imported collection.
type ImportedItem struct {
	Folder   bool            `json:"folder"`
	Name     string          `json:"name"`
	Defaults domain.Defaults `json:"defaults"`
	Request  *domain.Request `json:"request"`
	Items    []ImportedItem  `json:"items"`
}

// ImportedEnvironment is an environment of an import.
type ImportedEnvironment = domain.Environment

// count returns the requests and folders of a tree.
func count(items []ImportedItem) (requests int, folders int) {
	for _, item := range items {
		if item.Folder {
			folders++
			childRequests, childFolders := count(item.Items)
			requests += childRequests
			folders += childFolders
		} else {
			requests++
		}
	}
	return requests, folders
}

// translation is one pm.* call and its bru.* equivalent.
type translation struct {
	pattern     *regexp.Regexp
	replacement string
}

// translations follow Bruno's own Postman translation.
var translations = []translation{
	{regexp.MustCompile(`pm\.setNextRequest\(\s*null\s*\)`), "bru.runner.stopExecution()"},
	{regexp.MustCompile(`postman\.setNextRequest\(\s*null\s*\)`), "bru.runner.stopExecution()"},
	{regexp.MustCompile(`pm\.execution\.setNextRequest\(\s*null\s*\)`), "bru.runner.stopExecution()"},
	{regexp.MustCompile(`pm\.execution\.skipRequest\(\)`), "bru.runner.skipRequest()"},
	{regexp.MustCompile(`pm\.execution\.setNextRequest\(`), "bru.runner.setNextRequest("},
	{regexp.MustCompile(`pm\.setNextRequest\(`), "bru.runner.setNextRequest("},
	{regexp.MustCompile(`postman\.setNextRequest\(`), "bru.runner.setNextRequest("},
	{regexp.MustCompile(`pm\.environment\.get\(`), "bru.getEnvVar("},
	{regexp.MustCompile(`pm\.environment\.set\(`), "bru.setEnvVar("},
	{regexp.MustCompile(`pm\.environment\.has\(`), "bru.hasEnvVar("},
	{regexp.MustCompile(`pm\.environment\.unset\(`), "bru.deleteEnvVar("},
	{regexp.MustCompile(`pm\.environment\.name`), "bru.getEnvName()"},
	{regexp.MustCompile(`pm\.environment\.toObject\(\)`), "bru.getAllEnvVars()"},
	{regexp.MustCompile(`pm\.globals\.get\(`), "bru.getGlobalEnvVar("},
	{regexp.MustCompile(`pm\.globals\.set\(`), "bru.setGlobalEnvVar("},
	{regexp.MustCompile(`pm\.globals\.has\(`), "bru.hasGlobalEnvVar("},
	{regexp.MustCompile(`pm\.globals\.unset\(`), "bru.deleteGlobalEnvVar("},
	{regexp.MustCompile(`pm\.collectionVariables\.get\(`), "bru.getVar("},
	{regexp.MustCompile(`pm\.collectionVariables\.set\(`), "bru.setVar("},
	{regexp.MustCompile(`pm\.collectionVariables\.has\(`), "bru.hasVar("},
	{regexp.MustCompile(`pm\.collectionVariables\.unset\(`), "bru.deleteVar("},
	{regexp.MustCompile(`pm\.variables\.get\(`), "bru.getVar("},
	{regexp.MustCompile(`pm\.variables\.set\(`), "bru.setVar("},
	{regexp.MustCompile(`pm\.variables\.has\(`), "bru.hasVar("},
	{regexp.MustCompile(`pm\.variables\.unset\(`), "bru.deleteVar("},
	{regexp.MustCompile(`pm\.variables\.replaceIn\(`), "bru.interpolate("},
	{regexp.MustCompile(`pm\.iterationData\.get\(`), "bru.runner.iterationData.get("},
	{regexp.MustCompile(`pm\.iterationData\.has\(`), "bru.runner.iterationData.has("},
	{regexp.MustCompile(`pm\.iterationData\.toObject\(\)`), "bru.runner.iterationData.toObject()"},
	{regexp.MustCompile(`pm\.info\.requestName`), "req.getName()"},
	// iterationCount goes first: pm.info.iteration is a prefix of it.
	{regexp.MustCompile(`pm\.info\.iterationCount`), "bru.runner.totalIterations"},
	{regexp.MustCompile(`pm\.info\.iteration`), "bru.runner.iterationIndex"},
	{regexp.MustCompile(`pm\.test\(`), "test("},
	{regexp.MustCompile(`pm\.expect\(`), "expect("},
	{regexp.MustCompile(`pm\.expect\.fail\(`), "expect.fail("},
	{regexp.MustCompile(`pm\.response\.to\.have\.status\(\s*(\d+)\s*\)`), "expect(res.getStatus()).to.equal($1)"},
	{regexp.MustCompile(`pm\.response\.to\.have\.header\(`), "expect(res.getHeaders()).to.have.property("},
	{regexp.MustCompile(`pm\.response\.to\.be\.ok`), "expect(res.getStatus()).to.be.within(200, 299)"},
	{regexp.MustCompile(`pm\.response\.json\(\)`), "res.getBody()"},
	{regexp.MustCompile(`pm\.response\.text\(\)`), "(typeof res.getBody() === 'string' ? res.getBody() : JSON.stringify(res.getBody()))"},
	{regexp.MustCompile(`pm\.response\.code`), "res.getStatus()"},
	{regexp.MustCompile(`pm\.response\.status`), "res.getStatusText()"},
	{regexp.MustCompile(`pm\.response\.responseTime`), "res.getResponseTime()"},
	{regexp.MustCompile(`pm\.response\.headers\.get\(`), "res.getHeader("},
	{regexp.MustCompile(`pm\.response\.headers`), "res.getHeaders()"},
	{regexp.MustCompile(`pm\.request\.headers\.add\(`), "req.headerList.add("},
	{regexp.MustCompile(`pm\.request\.headers\.upsert\(`), "req.headerList.upsert("},
	{regexp.MustCompile(`pm\.request\.headers\.remove\(`), "req.deleteHeader("},
	{regexp.MustCompile(`pm\.request\.headers\.get\(`), "req.getHeader("},
	{regexp.MustCompile(`pm\.request\.url\.toString\(\)`), "req.getUrl()"},
	{regexp.MustCompile(`pm\.request\.url`), "req.getUrl()"},
	{regexp.MustCompile(`pm\.request\.method`), "req.getMethod()"},
	{regexp.MustCompile(`pm\.request\.body\.raw`), "req.getBody({ raw: true })"},
	{regexp.MustCompile(`pm\.request\.body`), "req.getBody()"},
	{regexp.MustCompile(`pm\.sendRequest\(`), "bru.sendRequest("},
	{regexp.MustCompile(`pm\.cookies\.get\(`), "bru.cookies.get("},
	{regexp.MustCompile(`pm\.cookies\.has\(`), "bru.cookies.has("},
	{regexp.MustCompile(`pm\.cookies\.jar\(\)`), "bru.cookies.jar()"},
	{regexp.MustCompile(`postman\.setEnvironmentVariable\(`), "bru.setEnvVar("},
	{regexp.MustCompile(`postman\.getEnvironmentVariable\(`), "bru.getEnvVar("},
	{regexp.MustCompile(`postman\.clearEnvironmentVariable\(`), "bru.deleteEnvVar("},
	{regexp.MustCompile(`postman\.setGlobalVariable\(`), "bru.setGlobalEnvVar("},
	{regexp.MustCompile(`postman\.getGlobalVariable\(`), "bru.getGlobalEnvVar("},
	{regexp.MustCompile(`\bresponseBody\b`), "JSON.stringify(res.getBody())"},
	{regexp.MustCompile(`\bresponseCode\.code\b`), "res.getStatus()"},
	{regexp.MustCompile(`\bresponseTime\b`), "res.getResponseTime()"},
}

// legacyTestPattern is the old tests["name"] = expression syntax.
var legacyTestPattern = regexp.MustCompile(`(?m)^(\s*)tests\[\s*(["'][^"']*["'])\s*\]\s*=\s*(.+?);?\s*$`)

// unsupportedPattern finds pm calls with no equivalent.
var unsupportedPattern = regexp.MustCompile(`\b(pm\.[A-Za-z]+(?:\.[A-Za-z]+)?)`)

// TranslateScript turns a Postman script into one for bru. Calls with no
// equivalent are commented out with a note, and counted by name.
func TranslateScript(script string) (string, int, map[string]int) {
	unsupported := map[string]int{}
	if strings.TrimSpace(script) == "" {
		return "", 0, unsupported
	}
	translated := 0
	result := legacyTestPattern.ReplaceAllStringFunc(script, func(match string) string {
		translated++
		parts := legacyTestPattern.FindStringSubmatch(match)
		return parts[1] + "test(" + parts[2] + ", function () { expect(Boolean(" + parts[3] + ")).to.equal(true); });"
	})
	for _, rule := range translations {
		count := len(rule.pattern.FindAllStringIndex(result, -1))
		if count > 0 {
			translated += count
			result = rule.pattern.ReplaceAllString(result, rule.replacement)
		}
	}
	lines := strings.Split(result, "\n")
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		matches := unsupportedPattern.FindAllString(line, -1)
		if len(matches) == 0 {
			continue
		}
		for _, match := range matches {
			unsupported[match]++
		}
		lines[index] = "// Not supported in Rivet (" + strings.Join(matches, ", ") + "): " + line
	}
	return strings.Join(lines, "\n"), translated, unsupported
}

// describeUnsupported writes the import notes about untranslated calls.
func describeUnsupported(counts map[string]int) []string {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	notes := []string{}
	for _, name := range names {
		if counts[name] == 1 {
			notes = append(notes, "1 script line uses "+name+", which is not supported and is commented out.")
		} else {
			notes = append(notes, itoa(counts[name])+" script lines use "+name+", which is not supported and are commented out.")
		}
	}
	return notes
}

// pluralize writes "1 request" or "3 requests".
func pluralize(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return itoa(count) + " " + noun + "s"
}
