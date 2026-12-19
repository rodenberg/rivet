/** Lines the Script tab's snippets menu inserts. */
export const SCRIPT_SNIPPETS: { label: string; code: string }[] = [
  { label: 'Set a variable', code: 'bru.setVar("name", res.getBody().id);\n' },
  { label: 'Set an environment variable', code: 'bru.setEnvVar("token", res.getBody().token);\n' },
  { label: 'Read a header', code: 'const value = res.getHeader("content-type");\n' },
  { label: 'Set a request header', code: 'req.setHeader("X-Request-Id", require("uuid").v4());\n' },
  { label: 'Send another request', code: 'const response = await bru.sendRequest({ url: "https://example.com", method: "GET" });\nconsole.log(response.status);\n' },
  { label: 'Run a request of the collection', code: 'const response = await bru.runRequest("Folder/Request name");\n' },
  { label: 'Skip this request (runner)', code: 'bru.runner.skipRequest();\n' },
  { label: 'Choose the next request (runner)', code: 'bru.setNextRequest("Request name");\n' },
  { label: 'Stop the run', code: 'bru.runner.stopExecution();\n' },
  { label: 'Test the status', code: 'test("status is 200", function () {\n  expect(res.getStatus()).to.equal(200);\n});\n' },
  { label: 'Test a JSON field', code: 'test("has an id", function () {\n  expect(res.getBody()).to.have.property("id");\n});\n' },
  { label: 'Test the response time', code: 'test("responds in under 500 ms", function () {\n  expect(res.getResponseTime()).to.be.below(500);\n});\n' },
];
