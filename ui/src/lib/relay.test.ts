import { createHash } from "node:crypto";
import { expect, it, vi } from "vitest";
import queries from "../../dist/queries.json";
import members from "../routes/__generated__/membersQuery.graphql";
import { createEnvironment } from "./relay";

it("sends only the compiled ID, operation name and variables in production", async () => {
  const fetch = vi.fn<typeof globalThis.fetch>(async () =>
    Response.json({ data: {} }),
  );
  vi.stubEnv("DEV", false);
  vi.stubGlobal("fetch", fetch);
  try {
    const variables = { after: "cursor" };
    await createEnvironment()
      .getNetwork()
      .execute(members.params, variables, {})
      .toPromise();

    const document = Object.values(queries).find((text) =>
      text.startsWith("query membersQuery("),
    );
    expect(document).toBeDefined();
    const sha256Hash = createHash("sha256").update(document!).digest("hex");
    expect(members.params.text).toBeNull();
    expect(JSON.parse(fetch.mock.calls[0][1]?.body as string)).toEqual({
      operationName: "membersQuery",
      variables,
      extensions: { persistedQuery: { version: 1, sha256Hash } },
    });
  } finally {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  }
});
