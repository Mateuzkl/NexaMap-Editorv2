import { expect, it, vi } from "vitest";

const appearances = vi.hoisted(() => vi.fn());
vi.mock("./api", () => ({ MapService: { Appearances: appearances } }));

import { Appearances } from "./appearances";

it("drops answers asked for before clear and asks again", async () => {
	vi.useFakeTimers();
	vi.stubGlobal("window", globalThis);
	const answers: ((list: unknown[]) => void)[] = [];
	appearances.mockImplementation(() => new Promise((resolve) => answers.push(resolve)));
	const looks = new Appearances(() => {});
	looks.items.get(100);
	await vi.advanceTimersByTimeAsync(0);
	looks.clear();
	looks.items.get(100);
	await vi.advanceTimersByTimeAsync(0);
	expect(answers).toHaveLength(2);
	answers[0]([]);
	await vi.advanceTimersByTimeAsync(0);
	expect(looks.items.get(100)).toBeUndefined();
	answers[1]([]);
	await vi.advanceTimersByTimeAsync(0);
	expect(looks.items.get(100)).toBeNull();
	looks.dispose();
	vi.useRealTimers();
	vi.unstubAllGlobals();
});
