import { describe, expect, it } from "vitest";
import { toDescription } from "./description";

describe("toDescription", () => {
	it("turns task lists into bullet lists and drops attachments and locations", () => {
		expect(
			toDescription({
				v: 1,
				blocks: [
					{
						type: "list",
						style: "task",
						items: [
							{
								id: "a",
								checked: true,
								content: [{ type: "text", text: "Oil" }],
							},
						],
					},
					{ type: "attachment", id: "f1" },
					{ type: "location", lat: 48.2, lng: 16.37, label: "Vienna" },
				],
			}),
		).toEqual({
			v: 1,
			blocks: [
				{
					type: "list",
					style: "bullet",
					items: [{ content: [{ type: "text", text: "Oil" }] }],
				},
			],
		});
	});

	it("is null without text", () => {
		expect(
			toDescription({
				v: 1,
				blocks: [
					{ type: "paragraph", content: [{ type: "text", text: "  " }] },
					{ type: "divider" },
				],
			}),
		).toBeNull();
	});
});
