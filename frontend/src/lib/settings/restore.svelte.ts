import { importData, type DataImportResult } from '#lib/api/data-import.js';
import { FileImport } from './file-import.svelte';

export class Restore extends FileImport<DataImportResult> {
	constructor(send = importData) {
		super(send);
	}
}
