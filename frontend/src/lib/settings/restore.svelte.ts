import { importData, type DataImportResult } from '#lib/api/data-import.js';
import { Action } from '#lib/data/resource.svelte.js';

/** Preview, then restore. The preview holds its file, so only a previewed file can be restored. */
export class Restore {
	file = $state.raw<Blob>();
	preview = $state.raw<{ file: Blob; report: DataImportResult }>();
	confirming = $state(false);
	readonly action = new Action();
	readonly #send: typeof importData;

	constructor(send = importData) {
		this.#send = send;
	}

	choose(file?: Blob) {
		this.file = file;
		this.preview = undefined;
		this.action.error = undefined;
	}

	async check() {
		const file = this.file;
		if (!file || this.action.pending) return;
		this.preview = undefined;
		await this.action.run(async () => {
			const report = await this.#send(file);
			if (file === this.file && report.dryRun) this.preview = { file, report };
		});
	}

	/** Resolves to whether the data was restored. */
	async confirm(allowed: () => boolean): Promise<boolean> {
		const file = this.preview?.file;
		if (!file || this.action.pending || !allowed()) return false;
		this.confirming = true;
		const ok = await this.action.run(() => this.#send(file, { dryRun: false }));
		this.preview = undefined;
		this.confirming = false;
		return ok;
	}
}
