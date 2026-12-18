<script lang="ts">
	import { onMount } from 'svelte';
	import {
		BarController,
		BarElement,
		CategoryScale,
		Chart,
		Filler,
		Legend,
		LinearScale,
		LineController,
		LineElement,
		PointElement,
		Tooltip,
		type ChartConfiguration
	} from 'chart.js';

	// chart.js's ESM entry never registers anything by itself: without this,
	// the first chart throws "category is not a registered scale" and takes
	// the page down with it. The bundle here is exactly what the component
	// renders.
	Chart.register(
		BarController,
		BarElement,
		CategoryScale,
		Filler,
		Legend,
		LinearScale,
		LineController,
		LineElement,
		PointElement,
		Tooltip
	);
	import {
		CHART_PALETTE,
		colorSlot,
		fmtCompact,
		parseColor,
		rightAxisOf,
		withAlpha,
		type ChartSeries,
		type RGB
	} from '#lib/admin/api.js';

	interface Props {
		type: 'line' | 'bar';
		labels: string[];
		series: ChartSeries[];
		/** Plot height in px; the canvas fills it responsively. */
		height?: number;
	}

	let { type, labels, series, height = 260 }: Props = $props();

	type AdminChart = Chart<'line' | 'bar', (number | null)[], string>;

	let canvas: HTMLCanvasElement | undefined = $state();
	// Raw state: only the assignment is tracked, the Chart instance itself is
	// never proxied. The data $effect below depends on this, so it is
	// guaranteed to run once after the chart exists, whatever the order the
	// mount callbacks ran in.
	let chart: AdminChart | null = $state.raw(null);
	let theme: Theme | null = null;

	// The chart's theme: the resolved design tokens it paints with, read once
	// at mount. A hidden probe resolves each palette entry the way a canvas
	// paints it, so var() chains and color-mix() land as real colors.
	type Theme = {
		colors: string[];
		ink: string;
		inkHi: string;
		faint: string;
		line: string;
		surface: string;
		tooltipBg: string;
		font: string;
	};

	// The out stack of a source wears its color dimmed; a line washes its
	// area lightly under the stroke.
	const OUT_ALPHA = 0.55;
	const FILL_ALPHA = 0.12;

	// A computed value the parser cannot read — an exotic color space or a
	// future syntax — still resolves through a 1×1 canvas: paint it, read
	// the pixel back as 0-255 channels. A fill style the engine refuses
	// leaves the sentinel untouched, which is the refusal signal.
	function pixelOf(value: string): RGB | null {
		const canvas = document.createElement('canvas');
		canvas.width = 1;
		canvas.height = 1;
		const ctx = canvas.getContext('2d', { willReadFrequently: true });
		if (!ctx) return null;
		ctx.fillStyle = '#010203';
		const refused = ctx.fillStyle;
		ctx.fillStyle = value;
		if (ctx.fillStyle === refused) return null;
		ctx.fillRect(0, 0, 1, 1);
		const d = ctx.getImageData(0, 0, 1, 1).data;
		return { r: d[0], g: d[1], b: d[2], a: d[3] / 255 };
	}

	// The one normalization gate: nothing downstream of resolveColor ever
	// sees color()/oklch() or any other form — only concrete rgb()/rgba().
	function toConcreteRgb(value: string): string {
		const parsed = parseColor(value) ?? pixelOf(value);
		if (!parsed) return value;
		return parsed.a >= 1
			? `rgb(${parsed.r}, ${parsed.g}, ${parsed.b})`
			: `rgba(${parsed.r}, ${parsed.g}, ${parsed.b}, ${parsed.a})`;
	}

	function resolveColor(expr: string, fallback: string): string {
		if (typeof document === 'undefined') return fallback;
		const probe = document.createElement('span');
		probe.style.display = 'none';
		probe.style.color = expr;
		document.documentElement.appendChild(probe);
		const value = getComputedStyle(probe).color;
		probe.remove();
		return value ? toConcreteRgb(value) : fallback;
	}

	function readTheme(): Theme {
		let font = 'system-ui, sans-serif';
		if (typeof document !== 'undefined') {
			font =
				getComputedStyle(document.documentElement).getPropertyValue('--ra-font-body').trim() ||
				font;
		}
		return {
			colors: CHART_PALETTE.map((expr) => resolveColor(expr, '#808080')),
			ink: resolveColor('var(--ra-ink)', '#CFC3E0'),
			inkHi: resolveColor('var(--ra-ink-hi)', '#F2ECFA'),
			faint: resolveColor('var(--ra-ink-faint)', '#6E6288'),
			line: resolveColor('var(--ra-line)', '#392258'),
			surface: resolveColor('var(--ra-surface)', '#1B1029'),
			tooltipBg: resolveColor('var(--ra-canvas-2)', '#241539'),
			font
		};
	}

	function datasetsOf(list: ChartSeries[], theme: Theme, chartType: 'line' | 'bar') {
		return list.map((s, i) => {
			// A series carrying a key (a flow's source) wears its own stable
			// color wherever it appears: in and out stacks of one source match,
			// and colors survive ranges adding or dropping sources. Series
			// without a key fall back to cycling by position.
			const color =
				s.key !== undefined
					? theme.colors[colorSlot(s.key, theme.colors.length)]
					: theme.colors[i % theme.colors.length];
			const outStack = s.stack === 'out';
			return {
				label: s.label,
				data: [...s.data],
				stack: s.stack,
				// A series naming the right axis plots against it; everything
				// else keeps chart.js's default left one.
				yAxisID: s.axis === 'right' ? 'right' : undefined,
				backgroundColor: outStack
					? withAlpha(color, OUT_ALPHA)
					: chartType === 'line'
						? withAlpha(color, FILL_ALPHA)
						: color,
				borderColor: chartType === 'line' ? color : theme.surface,
				// Bar segments wear a hairline in the surface color, so two
				// segments of the same color (two hashed unknowns can collide)
				// still read as separate bars.
				borderWidth: chartType === 'line' ? 2 : 1,
				fill: chartType === 'line',
				pointRadius: 0,
				pointHoverRadius: 3,
				tension: 0.3
			};
		});
	}

	// The chart's scales: the day axis, the left y one, and — only when some
	// series asks for it — a second y scale on the right, titled by the
	// series that live there and starting where the data starts, so a small
	// currency next to a big one is not flattened onto the floor.
	function scalesOf(list: ChartSeries[], theme: Theme) {
		const stacked = list.some((s) => s.stack !== undefined);
		const right = rightAxisOf(list);
		const scales: NonNullable<ChartConfiguration<'line' | 'bar'>['options']>['scales'] = {
			x: {
				stacked,
				grid: { display: false },
				border: { color: theme.line },
				ticks: { color: theme.faint, maxRotation: 0, maxTicksLimit: 12 }
			},
			y: {
				stacked,
				grid: { color: withAlpha(theme.line, 0.6) },
				border: { display: false },
				ticks: { color: theme.faint, callback: (v) => fmtCompact.format(Number(v)) }
			}
		};
		if (right.needed) {
			scales.right = {
				position: 'right',
				grid: { display: false },
				border: { display: false },
				beginAtZero: false,
				ticks: { color: theme.faint, callback: (v) => fmtCompact.format(Number(v)) },
				title: {
					display: true,
					text: right.title,
					color: theme.faint,
					font: { family: theme.font, size: 10 }
				}
			};
		}
		return scales;
	}

	onMount(() => {
		if (!canvas) return;

		theme = readTheme();

		const config: ChartConfiguration<'line' | 'bar', (number | null)[], string> = {
			type,
			// The $effect below is the single applier of data; the chart is
			// born empty and filled on the effect's first run.
			data: { labels: [], datasets: [] },
			options: {
				responsive: true,
				maintainAspectRatio: false,
				animation: { duration: 200 },
				interaction: { mode: 'index', intersect: false },
				font: { family: theme.font, size: 11 },
				plugins: {
					legend: {
						position: 'top',
						align: 'end',
						labels: {
							color: theme.ink,
							boxWidth: 10,
							boxHeight: 10,
							font: { family: theme.font, size: 11 },
							// A source wears its label once: its second dataset
							// (the out stack) repeats the label and stays out of
							// the legend.
							filter: (item, data) => {
								const label = data.datasets[item.datasetIndex ?? -1]?.label;
								if (!label) return true;
								return data.datasets.findIndex((d) => d.label === label) === item.datasetIndex;
							}
						}
					},
					tooltip: {
						backgroundColor: theme.tooltipBg,
						borderColor: theme.line,
						borderWidth: 1,
						titleColor: theme.inkHi,
						bodyColor: theme.ink,
						titleFont: { family: theme.font },
						bodyFont: { family: theme.font },
						callbacks: {
							label: (item) => `${item.dataset.label}: ${fmtCompact.format(Number(item.parsed.y))}`
						}
					}
				},
				scales: scalesOf(series, theme)
			}
		};

		chart = new Chart(canvas, config);

		return () => {
			chart?.destroy();
			chart = null;
		};
	});

	// Fresh labels and series redraw the same chart; only the type is fixed
	// per instance. The scales are rebuilt too, so a right axis appears or
	// goes with the series that ask for it. The props are read before the
	// guard so the effect tracks them even on the runs it returns early
	// from.
	$effect(() => {
		const nextLabels = labels;
		const nextSeries = series;
		if (!chart || !theme) return;
		chart.options.scales = scalesOf(nextSeries, theme);
		chart.data.labels = [...nextLabels];
		chart.data.datasets = datasetsOf(nextSeries, theme, type);
		chart.update();
	});
</script>

<div class="relative" style="height: {height}px">
	<canvas bind:this={canvas}></canvas>
</div>
