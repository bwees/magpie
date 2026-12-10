import { describe, expect, it } from 'vitest';
import ArrowDownToLine from '@lucide/svelte/icons/arrow-down-to-line';
import CircleAlert from '@lucide/svelte/icons/circle-alert';
import CircleCheck from '@lucide/svelte/icons/circle-check';
import CircleDashed from '@lucide/svelte/icons/circle-dashed';
import Clock from '@lucide/svelte/icons/clock';
import FolderInput from '@lucide/svelte/icons/folder-input';
import LoaderCircle from '@lucide/svelte/icons/loader-circle';
import Search from '@lucide/svelte/icons/search';
import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
import {
	STAGE_STYLES,
	StatusSize,
	StatusStage,
	StatusTone,
	TONE_DOT,
	TONE_SOFT,
	TONE_TEXT,
	ICON_SIZE_CLASSES
} from './status';
import { STAGE_ICONS } from './status-icons';

describe('status stages', () => {
	it.each([
		[StatusStage.REQUESTED, Clock, StatusTone.WAITING],
		[StatusStage.SEARCHING, Search, StatusTone.WAITING],
		[StatusStage.DOWNLOADING, ArrowDownToLine, StatusTone.ACQUIRING],
		[StatusStage.IMPORTING, FolderInput, StatusTone.ACQUIRING],
		[StatusStage.PROCESSING, LoaderCircle, StatusTone.PROCESSING],
		[StatusStage.AVAILABLE, CircleCheck, StatusTone.DONE],
		[StatusStage.FAILED, TriangleAlert, StatusTone.ACTION],
		[StatusStage.MISSING, CircleDashed, StatusTone.INFO],
		[StatusStage.INCOMPLETE, CircleAlert, StatusTone.WAITING]
	])('%s uses its icon and tone', (stage, icon, tone) => {
		expect(STAGE_ICONS[stage]).toBe(icon);
		expect(STAGE_STYLES[stage].tone).toBe(tone);
	});

	it('animates only the running stage', () => {
		const running = Object.values(StatusStage).filter((stage) => STAGE_STYLES[stage].running);
		expect(running).toEqual([StatusStage.PROCESSING]);
	});

	it('gives each stage a label for the tooltip and screen readers', () => {
		for (const stage of Object.values(StatusStage)) {
			expect(STAGE_STYLES[stage].label).not.toBe('');
		}
	});
});

describe('status tones', () => {
	it('use the status tokens, never raw Tailwind colours', () => {
		for (const classes of [TONE_SOFT, TONE_TEXT, TONE_DOT]) {
			for (const tone of Object.values(StatusTone)) {
				expect(classes[tone]).toMatch(/status-/);
				expect(classes[tone]).not.toMatch(/(amber|emerald|blue|red|green|teal)-\d/);
			}
		}
	});

	it('keeps acquiring and processing on different tokens', () => {
		expect(TONE_SOFT[StatusTone.ACQUIRING]).not.toBe(TONE_SOFT[StatusTone.PROCESSING]);
	});
});

describe('status icon sizes', () => {
	it('is 24 px, and 20 px on phones', () => {
		expect(ICON_SIZE_CLASSES[StatusSize.DEFAULT]).toBe('size-5 sm:size-6');
		expect(ICON_SIZE_CLASSES[StatusSize.SMALL]).toBe('size-5');
	});
});
