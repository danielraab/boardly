import { describe, expect, it } from "vitest";
import { docFromText } from "./fromText";

describe("docFromText", () => {
	it("makes paragraphs, line breaks and links", () => {
		expect(
			docFromText("Read https://example.org/a.\nnow\n\n  \nSecond\r\n"),
		).toEqual({
			v: 1,
			blocks: [
				{
					type: "paragraph",
					content: [
						{ type: "text", text: "Read " },
						{
							type: "link",
							url: "https://example.org/a",
							content: [{ type: "text", text: "https://example.org/a" }],
						},
						{ type: "text", text: "." },
						{ type: "break" },
						{ type: "text", text: "now" },
					],
				},
				{ type: "paragraph", content: [{ type: "text", text: "Second" }] },
			],
		});
	});

	it("is empty for blank text", () => {
		expect(docFromText(" \n ")).toEqual({ v: 1, blocks: [] });
	});
});
