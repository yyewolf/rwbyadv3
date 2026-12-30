<script lang="ts">
	import { onMount } from 'svelte';
	import { browser } from '$app/env';
	import { page } from '$app/state';
	import { gsap } from 'gsap';
	import { Button, Panel, EASE_OUT } from '@rwby/design-core';

	// Define error types
	const errorTypes: Record<
		string,
		{ code: string; title: string; message: string; hint: string; icon: string }
	> = {
		'404': {
			code: '404',
			title: 'Not Found',
			message: 'The resource you requested could not be found.',
			hint: 'Please check the URL and try again.',
			icon: 'question-mark'
		},
		'403': {
			code: '403',
			title: 'Forbidden',
			message: 'You do not have permission to access this resource.',
			hint: 'Please log in or contact support if you believe this is an error.',
			icon: 'lock'
		},
		'401': {
			code: '401',
			title: 'Unauthorized',
			message: 'Authentication is required to access this resource.',
			hint: 'Please log in to continue.',
			icon: 'key'
		},
		'500': {
			code: '500',
			title: 'Internal Server Error',
			message: 'An unexpected error occurred on the server.',
			hint: 'Please try again in a few seconds or contact support.',
			icon: 'server'
		},
		auth_error: {
			code: '403',
			title: 'Authentication Error',
			message: 'There was a problem with the authentication process.',
			hint: 'Try again in a few seconds or use a different login method.',
			icon: 'user'
		},
		github_star_error: {
			code: 'GitHub',
			title: 'GitHub Star Error',
			message: 'There was a problem verifying your GitHub star.',
			hint: 'Make sure you have starred the repository and try again.',
			icon: 'github'
		},
		github_account_error: {
			code: 'GitHub',
			title: 'Star Not Rewarded',
			message: 'This GitHub account cannot claim the star reward.',
			hint: 'The bot sent you the reason in your Discord DMs.',
			icon: 'github'
		},
		trade_error: {
			code: '404',
			title: 'Trade Not Found',
			message: 'The trade you requested could not be found or has been completed.',
			hint: 'Check if the trade ID is correct or try accessing your trades list.',
			icon: 'exchange'
		},
		market_error: {
			code: '404',
			title: 'Market Item Not Found',
			message: 'The market item you requested could not be found or has been sold.',
			hint: 'Return to the market to browse available items.',
			icon: 'shopping'
		},
		default: {
			code: 'Error',
			title: 'Unknown Error',
			message: 'An unknown error occurred.',
			hint: 'Please try again or contact support.',
			icon: 'alert'
		}
	};

	// Function to get error details from URL param
	function getErrorDetails() {
		const errorParam = page.url.searchParams.get('error');
		return errorTypes[errorParam ?? 'default'];
	}

	// Current error. Prerendering may not read the query, so the shell
	// renders the default and the browser fills in the real one.
	const error = browser ? getErrorDetails() : errorTypes.default;

	// Function to handle return to home
	function goHome() {
		window.location.href = '/';
	}

	onMount(() => {
		if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;

		// One snappy fade-up on the card. GSAP defers tweens whose target has a
		// CSS transition, so the animated wrapper itself must not have one.
		gsap.fromTo(
			'.panel-card',
			{ opacity: 0, y: 24 },
			{ opacity: 1, y: 0, duration: 0.35, ease: EASE_OUT, clearProps: 'all' }
		);
	});
</script>

<div class="ra-backdrop font-body flex h-screen w-full items-center justify-center px-4">
	<div class="panel-card w-full max-w-md">
		<Panel variant="stone">
			<div class="text-center">
				<div class="error-icon mb-6 flex justify-center">
					<div
						class="text-danger flex h-16 w-16 items-center justify-center rounded-[var(--ra-radius-lg)] bg-[color-mix(in_oklab,var(--ra-danger)_16%,transparent)]"
					>
						{#if error.icon === 'question-mark'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<circle cx="12" cy="12" r="10"></circle>
								<line x1="12" y1="8" x2="12" y2="12"></line>
								<line x1="12" y1="16" x2="12.01" y2="16"></line>
							</svg>
						{:else if error.icon === 'lock'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<rect x="3" y="11" width="18" height="11" rx="2" ry="2"></rect>
								<path d="M7 11V7a5 5 0 0 1 10 0v4"></path>
							</svg>
						{:else if error.icon === 'key'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<path
									d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4"
								></path>
							</svg>
						{:else if error.icon === 'server'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<rect x="2" y="2" width="20" height="8" rx="2" ry="2"></rect>
								<rect x="2" y="14" width="20" height="8" rx="2" ry="2"></rect>
								<line x1="6" y1="6" x2="6.01" y2="6"></line>
								<line x1="6" y1="18" x2="6.01" y2="18"></line>
							</svg>
						{:else if error.icon === 'dungeon'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<path d="M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"></path>
								<polyline points="9 22 9 12 15 12 15 22"></polyline>
							</svg>
						{:else if error.icon === 'user'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"></path>
								<circle cx="12" cy="7" r="4"></circle>
							</svg>
						{:else if error.icon === 'github'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<path
									d="M9 19c-5 1.5-5-2.5-7-3m14 6v-3.87a3.37 3.37 0 0 0-.94-2.61c3.14-.35 6.44-1.54 6.44-7A5.44 5.44 0 0 0 20 4.77 5.07 5.07 0 0 0 19.91 1S18.73.65 16 2.48a13.38 13.38 0 0 0-7 0C6.27.65 5.09 1 5.09 1A5.07 5.07 0 0 0 5 4.77a5.44 5.44 0 0 0-1.5 3.78c0 5.42 3.3 6.61 6.44 7A3.37 3.37 0 0 0 9 18.13V22"
								></path>
								<path d="M13 16.5v-3" stroke-width="2"></path>
							</svg>
						{:else if error.icon === 'exchange'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<polyline points="17 1 21 5 17 9"></polyline>
								<line x1="3" y1="5" x2="21" y2="5"></line>
								<polyline points="7 23 3 19 7 15"></polyline>
								<line x1="21" y1="19" x2="3" y2="19"></line>
							</svg>
						{:else if error.icon === 'shopping'}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<path d="M6 2L3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z"></path>
								<line x1="3" y1="6" x2="21" y2="6"></line>
								<path d="M16 10a4 4 0 0 1-8 0"></path>
							</svg>
						{:else}
							<svg
								xmlns="http://www.w3.org/2000/svg"
								class="h-9 w-9"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
								stroke-linejoin="round"
							>
								<circle cx="12" cy="12" r="10"></circle>
								<line x1="12" y1="8" x2="12" y2="12"></line>
								<line x1="12" y1="16" x2="12.01" y2="16"></line>
							</svg>
						{/if}
					</div>
				</div>
				<div class="error-code font-display text-danger text-4xl font-bold">{error.code}</div>
				<h1 class="error-title font-display text-ink-hi mt-2 text-2xl font-semibold tracking-tight">
					{error.title}
				</h1>
				<p class="error-message text-ink mt-3 text-sm leading-relaxed">{error.message}</p>

				<div
					class="error-hint border-line bg-canvas-0 mt-6 rounded-[var(--ra-radius-md)] border px-4 py-3"
				>
					<p class="text-ink text-sm">{error.hint}</p>
				</div>

				<div class="action-buttons mt-6 flex justify-center">
					<Button onclick={goHome}>Return to home</Button>
				</div>
			</div>
		</Panel>
	</div>
</div>

<svelte:head>
	<title>Error · RWBY Adventures</title>
</svelte:head>
