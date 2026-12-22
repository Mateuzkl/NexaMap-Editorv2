// The choices of the match dialog: which item each item of another server
// becomes in the map (0: it is left out).

import type { MatchChoice, MatchItem } from "../data/api";

export type Choices = Record<number, number>;

export type MatchFilter = "all" | "open" | "same" | "changed";

export const isSure = (item: MatchItem): boolean => item.state === "same" || item.state === "changed";

/** Whether the item still waits for the user: nothing is replaced unseen. */
export const isOpen = (item: MatchItem, choices: Choices): boolean =>
	choices[item.id] === undefined && !isSure(item) && !item.remembered;

/** The item it becomes now; suggestions that were not accepted count too. */
export const targetOf = (item: MatchItem, choices: Choices): number => choices[item.id] ?? item.to;

/** Accepts the suggestion of every open item of a state that has one. */
export function acceptSuggestions(items: MatchItem[], choices: Choices, state: "check" | "similar"): Choices {
	const next = { ...choices };
	for (const item of items) if (item.state === state && isOpen(item, choices) && item.to) next[item.id] = item.to;
	return next;
}

/** Leaves out every open item nothing was found for. */
export function leaveOutMissing(items: MatchItem[], choices: Choices): Choices {
	const next = { ...choices };
	for (const item of items) if (isOpen(item, choices) && !item.to) next[item.id] = 0;
	return next;
}

export const toList = (choices: Choices): MatchChoice[] =>
	Object.entries(choices).map(([id, to]) => ({ id: Number(id), to }));

export function filterItems(
	items: MatchItem[],
	filter: MatchFilter,
	query: string,
	nameOf: (id: number) => string,
): MatchItem[] {
	const text = query.trim().toLowerCase();
	return items.filter((item) => {
		if (filter === "open" && isSure(item)) return false;
		if ((filter === "same" || filter === "changed") && item.state !== filter) return false;
		if (!text) return true;
		return [String(item.id), item.name, String(item.to), nameOf(item.to)].some((value) =>
			value.toLowerCase().includes(text),
		);
	});
}
