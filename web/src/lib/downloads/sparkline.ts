export interface SparkPoint {
	index: number;
	value: number;
}

/** The unbroken parts of a line. A null value is a gap, so the line stops there and starts again after it. */
export function sparkRuns(values: (number | null)[]): SparkPoint[][] {
	const runs: SparkPoint[][] = [];
	let run: SparkPoint[] = [];
	values.forEach((value, index) => {
		if (value === null) {
			if (run.length > 0) runs.push(run);
			run = [];
			return;
		}
		run.push({ index, value });
	});
	if (run.length > 0) runs.push(run);
	return runs;
}
