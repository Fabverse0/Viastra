import { Action } from '#lib/data/resource.svelte.js';

/** Previews the import of a file unless dryRun is false. */
type Send<Report> = (file: Blob, options?: { dryRun?: boolean }) => Promise<Report>;

/** Preview, then import. The preview holds its file, so only a previewed file can be imported. */
export class FileImport<Report extends { dryRun: boolean }> {
	file = $state.raw<Blob>();
	preview = $state.raw<{ file: Blob; report: Report }>();
	/** What the last import did, until another file is picked or checked. */
	done = $state.raw<Report>();
	confirming = $state(false);
	readonly action = new Action();
	readonly #send: Send<Report>;

	constructor(send: Send<Report>) {
		this.#send = send;
	}

	choose(file?: Blob) {
		this.file = file;
		this.preview = undefined;
		this.done = undefined;
		this.action.error = undefined;
	}

	async check() {
		const file = this.file;
		if (!file || this.action.pending) return;
		this.preview = undefined;
		this.done = undefined;
		await this.action.run(
			() => this.#send(file),
			(report) => {
				if (file === this.file && report.dryRun) this.preview = { file, report };
			}
		);
	}

	/** Resolves to whether the file was imported. */
	async confirm(allowed: () => boolean = () => true): Promise<boolean> {
		const file = this.preview?.file;
		if (!file || this.action.pending || !allowed()) return false;
		this.confirming = true;
		const ok = await this.action.run(async () => {
			try {
				this.done = await this.#send(file, { dryRun: false });
			} finally {
				// The button goes away now, so that the action finds a new place for the focus.
				this.preview = undefined;
			}
		});
		this.confirming = false;
		return ok;
	}
}
