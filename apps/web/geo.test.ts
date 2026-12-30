import assert from "node:assert/strict";
import { test } from "node:test";
import { parseGeoRoute, publishedCases } from "./src/geo/routes.ts";
import { parseConsolePath } from "./src/console/paths.ts";

test("GEO pages take precedence over profile paths", () => {
  for (const [path, kind] of [["/geo", "home"], ["/geo/orders/", "orders"], ["/geo/cases", "cases"]]) {
    assert.equal(parseGeoRoute(path).kind, kind);
    assert.equal(parseConsolePath(path), null);
  }
  assert.deepEqual(parseGeoRoute("/geo/effect/0123456789ABCDEF"), {
    kind: "effect", title: "GEO 效果", code: "0123456789abcdef",
  });
  for (const path of ["/geo/other", "/geo/effect", "/geo/effect/123", "/geo/cases/foo/bar", "/geo/orders/2"]) {
    assert.equal(parseGeoRoute(path).kind, "missing");
  }
});

test("case detail requires a published, unique slug", () => {
  const item = { slug: "sample-1", title: "Test", summary: "", period: "", approach: "", results: "" };
  assert.equal(parseGeoRoute("/geo/cases/sample-1", []).kind, "missing");
  assert.equal(parseGeoRoute("/geo/cases/sample-1", [item]).kind, "case");
  for (const entry of publishedCases) {
    const route = parseGeoRoute("/geo/cases/" + entry.slug);
    assert.ok(route.kind === "case" && route.item === entry);
  }
});
