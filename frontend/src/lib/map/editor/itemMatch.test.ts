import { describe, expect, it } from "vitest";
import type { MatchItem } from "../data/api";
import { acceptSuggestions, filterItems, isOpen, leaveOutMissing, targetOf, toList } from "./itemMatch";

const item = (id: number, state: string, to: number, more: Partial<MatchItem> = {}): MatchItem =>
	({
		id,
		clientId: id,
		name: `item ${id}`,
		count: 1,
		image: "",
		state,
		reason: "",
		to,
		options: [],
		remembered: false,
		...more,
	}) as MatchItem;

const items = [
	item(1, "same", 1),
	item(2, "changed", 20),
	item(3, "check", 30),
	item(4, "similar", 40),
	item(5, "missing", 0),
	item(6, "missing", 0, { remembered: true }),
];

describe("item match", () => {
	const open = (choices: Record<number, number>) => items.filter((row) => isOpen(row, choices)).map((row) => row.id);

	it("waits only for the items that are not certain", () => {
		expect(open({})).toEqual([3, 4, 5]);
		expect(open({ 5: 0 })).toEqual([3, 4]);
	});

	it("accepts suggestions without touching what was chosen", () => {
		expect(acceptSuggestions(items, {}, "check")).toEqual({ 3: 30 });
		const choices = acceptSuggestions(items, { 3: 99 }, "similar");
		expect(choices).toEqual({ 3: 99, 4: 40 });
		expect(open(choices)).toEqual([5]);
	});

	it("leaves out only what nothing was found for", () => {
		expect(leaveOutMissing(items, {})).toEqual({ 5: 0 });
	});

	it("tells what each item becomes", () => {
		expect(targetOf(items[1], {})).toBe(20);
		expect(targetOf(items[1], { 2: 0 })).toBe(0);
		expect(toList({ 2: 0, 3: 30 })).toEqual([
			{ id: 2, to: 0 },
			{ id: 3, to: 30 },
		]);
	});

	it("filters by state and by either name or id", () => {
		const names = (id: number) => (id === 40 ? "oak tree" : "");
		const ids = (filter: Parameters<typeof filterItems>[1], query = "") =>
			filterItems(items, filter, query, names).map((row) => row.id);
		expect(ids("open")).toEqual([3, 4, 5, 6]);
		expect(ids("changed")).toEqual([2]);
		expect(ids("all", "OAK")).toEqual([4]);
		expect(ids("all", "item 5")).toEqual([5]);
	});
});
