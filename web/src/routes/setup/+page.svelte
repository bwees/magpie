<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import { Button } from '$lib/components/ui/button';
	import * as Card from '$lib/components/ui/card';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import WantedLanguagesStep from '$lib/catalog/WantedLanguagesStep.svelte';
	import ConnectionFields from '$lib/connections/ConnectionFields.svelte';
	import ConnectionResult from '$lib/connections/ConnectionResult.svelte';
	import HealthBadge from '$lib/connections/HealthBadge.svelte';
	import { LoadStatus } from '$lib/load-status';
	import MigrationWizard from '$lib/migration/MigrationWizard.svelte';
	import AuthFrame from '$lib/session/AuthFrame.svelte';
	import { getSession, SessionStatus } from '$lib/session/session.svelte';
	import RootFoldersPanel from '$lib/settings/library/RootFoldersPanel.svelte';
	import QualityPresetStep from '$lib/settings/quality/QualityPresetStep.svelte';
	import { SetupWizard } from '$lib/setup/setup-wizard.svelte';
	import StepList from '$lib/setup/StepList.svelte';
	import { StepKind, WIZARD_STEPS } from '$lib/setup/steps';

	const PERCENT = 100;

	const session = getSession();
	const wizard = new SetupWizard();

	const step = $derived(wizard.current);
	const form = $derived(step.service && wizard.connections.forms[step.service]);
	const health = $derived(step.service && wizard.connections.health[step.service]);
	const next = $derived(WIZARD_STEPS[wizard.index + 1]);
	const progress = $derived(((wizard.index + 1) / WIZARD_STEPS.length) * PERCENT);
	const primaryLabel = $derived.by(() => {
		if (form?.testing) return 'Testing…';
		if (wizard.blocked) return 'Test again';
		return 'Test and continue';
	});

	onMount(() => {
		if (session.status === SessionStatus.SIGNED_IN) {
			void wizard.resume();
			void wizard.folders.load();
		}
	});

	async function createAdmin(event: SubmitEvent) {
		event.preventDefault();
		const user = await wizard.createAdmin();
		if (!user) return;
		session.signedIn(user);
		void wizard.folders.load();
	}

	$effect(() => {
		if (wizard.finished) {
			session.finishWizard();
			goto('/', { replaceState: true });
		}
	});
</script>

{#snippet back()}
	{#if wizard.canGoBack}
		<Button variant="ghost" class="-ml-2" onclick={() => wizard.back()}>
			<ArrowLeft />Back
		</Button>
	{/if}
{/snippet}

{#snippet stepError()}
	{#if wizard.stepError}
		<p class="w-full text-sm text-destructive" role="alert">{wizard.stepError}</p>
	{/if}
{/snippet}

<AuthFrame title="Set up Magpie" wide>
	<div class="grid gap-6 md:grid-cols-[14rem_1fr] md:gap-8">
		<aside class="hidden md:block">
			<StepList {wizard} />
		</aside>

		<div class="grid min-w-0 content-start gap-3">
			<div class="grid gap-2 md:hidden">
				<div class="flex items-center justify-between text-[13px]">
					<span class="font-medium">Step {wizard.index + 1} of {WIZARD_STEPS.length}</span>
					{#if next}
						<span class="text-muted-foreground">Next: {next.label}</span>
					{/if}
				</div>
				<div
					class="h-1 overflow-hidden rounded-full bg-muted"
					role="progressbar"
					aria-label="Setup progress"
					aria-valuemin={1}
					aria-valuemax={WIZARD_STEPS.length}
					aria-valuenow={wizard.index + 1}
				>
					<div class="h-full rounded-full bg-primary" style:width="{progress}%"></div>
				</div>
			</div>

			<Card.Root class="min-w-0">
				<Card.Header>
					<p class="type-meta">
						<span class="hidden md:inline"
							>Step {wizard.index + 1} of {WIZARD_STEPS.length}&nbsp;·&nbsp;</span
						>{step.required ? 'Required' : 'Optional'}
					</p>
					<Card.Title class="flex flex-wrap items-center gap-2">
						{step.label}
						{#if health}
							<HealthBadge {health} />
						{/if}
					</Card.Title>
					<Card.Description>{step.description}</Card.Description>
				</Card.Header>

				{#if step.kind === StepKind.ACCOUNT}
					<Card.Content>
						<form id="admin-form" class="grid gap-3" onsubmit={createAdmin}>
							<div class="grid gap-1.5">
								<Label for="admin-username">Username</Label>
								<Input
									id="admin-username"
									autocomplete="username"
									bind:value={wizard.admin.username}
								/>
							</div>
							<div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
								<div class="grid min-w-0 gap-1.5">
									<Label for="admin-password">Password</Label>
									<Input
										id="admin-password"
										type="password"
										autocomplete="new-password"
										bind:value={wizard.admin.password}
									/>
								</div>
								<div class="grid min-w-0 gap-1.5">
									<Label for="admin-confirm">Confirm password</Label>
									<Input
										id="admin-confirm"
										type="password"
										autocomplete="new-password"
										bind:value={wizard.admin.confirmation}
									/>
								</div>
							</div>
							<p class="type-meta">{wizard.admin.hint ?? 'Use 12 characters or more.'}</p>
							{#if wizard.admin.error}
								<p class="text-sm text-destructive" role="alert">{wizard.admin.error}</p>
							{/if}
						</form>
					</Card.Content>
					<Card.Footer class="justify-end">
						<Button type="submit" form="admin-form" disabled={!wizard.admin.canSubmit}>
							{wizard.admin.submitting ? 'Creating…' : 'Create admin'}
						</Button>
					</Card.Footer>
				{:else if step.kind === StepKind.CONNECTION && form}
					<Card.Content class="grid gap-4">
						{#if wizard.connections.status === LoadStatus.LOADING}
							<Skeleton class="h-16 w-full" />
						{:else if wizard.connections.status === LoadStatus.ERROR}
							<div class="flex flex-wrap items-center gap-3">
								<p class="text-sm text-destructive">{wizard.connections.error}</p>
								<Button size="sm" variant="outline" onclick={() => wizard.connections.load()}>
									Retry
								</Button>
							</div>
						{:else}
							<ConnectionFields {form} disabled={form.busy || wizard.busy} />
							<ConnectionResult test={form.lastTest} label={form.spec.label} />
						{/if}
					</Card.Content>
					<Card.Footer class="flex-wrap items-center gap-x-3 gap-y-2">
						{@render back()}
						<div class="ml-auto flex flex-wrap items-center justify-end gap-3">
							{#if wizard.blocked && step.required}
								<span class="type-meta">
									{form.spec.label} is required. Fix the error to continue.
								</span>
							{:else if wizard.canSkip}
								<Button variant="ghost" disabled={form.busy} onclick={() => wizard.skip()}>
									Skip for now
								</Button>
							{/if}
							<Button
								disabled={form.busy ||
									wizard.busy ||
									wizard.connections.status !== LoadStatus.READY}
								onclick={() => wizard.complete()}
							>
								{primaryLabel}
							</Button>
						</div>
						{@render stepError()}
					</Card.Footer>
				{:else if step.kind === StepKind.LIBRARY_FOLDERS}
					<Card.Content>
						<RootFoldersPanel folders={wizard.folders} />
					</Card.Content>
					<Card.Footer class="flex-wrap items-center gap-x-3 gap-y-2">
						{@render back()}
						<div class="ml-auto flex items-center gap-3">
							{#if !wizard.canComplete && !wizard.busy}
								<span class="type-meta">Add a folder to continue.</span>
							{/if}
							<Button disabled={!wizard.canComplete} onclick={() => wizard.complete()}>
								Continue
							</Button>
						</div>
						{@render stepError()}
					</Card.Footer>
				{:else if step.kind === StepKind.QUALITY_PRESET}
					<QualityPresetStep
						isLast={wizard.isLast}
						{back}
						onDone={() => wizard.complete()}
						onSkip={() => wizard.skip()}
					/>
				{:else if step.kind === StepKind.LANGUAGES}
					<WantedLanguagesStep
						isLast={wizard.isLast}
						{back}
						onDone={() => wizard.complete()}
						onSkip={() => wizard.skip()}
					/>
				{/if}
				{#if wizard.stepError && (step.kind === StepKind.QUALITY_PRESET || step.kind === StepKind.LANGUAGES)}
					<Card.Content>{@render stepError()}</Card.Content>
				{/if}
				{#if step.kind === StepKind.ARR_IMPORT}
					<Card.Content>
						<MigrationWizard wizard={wizard.migration} />
					</Card.Content>
					<Card.Footer class="flex-wrap items-center gap-x-3 gap-y-2">
						{@render back()}
						<div class="ml-auto flex items-center gap-3">
							{#if wizard.migration.running}
								<span class="type-meta">Finish waits for the import job to end.</span>
							{/if}
							<Button disabled={!wizard.canFinish} onclick={() => wizard.finish()}>
								{wizard.busy ? 'Finishing…' : 'Finish setup'}
							</Button>
						</div>
						{@render stepError()}
					</Card.Footer>
				{/if}
			</Card.Root>
		</div>
	</div>
</AuthFrame>
