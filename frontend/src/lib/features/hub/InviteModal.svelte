<script lang="ts">
	import { app } from '$lib/app.svelte';
	import { copyText } from '$lib/clipboard';
	import Modal from '$lib/components/ui/Modal.svelte';

	/**
	 * Модалка выдачи ссылки-приглашения `klhub://` для подключения нового узла к Хабу.
	 */
	let {
		open = $bindable(false),
		title = '',
		invite = ''
	}: {
		open: boolean;
		title: string;
		invite: string;
	} = $props();

	let dialogEl: HTMLDialogElement | undefined = $state(undefined);

	async function handleCopy() {
		const ok = await copyText(invite, dialogEl);
		if (ok) {
			app.notifySuccess('Скопировано в буфер обмена');
		} else {
			app.notifyError('Не удалось скопировать — выделите текст вручную');
		}
	}
</script>

<Modal bind:open bind:dialogEl {title} width="520px">
	<div class="kl-dialog-body">
		<p class="kl-hint m-0">
			Вставьте эту ссылку на удалённом роутере в разделе <strong>«Хаб → Подключиться к хабу»</strong>:
		</p>
		<textarea
			class="kl-input mono"
			rows="4"
			readonly
			aria-label="Ссылка подключения klhub"
			value={invite}
			onclick={(e) => e.currentTarget.select()}
		></textarea>
	</div>
	{#snippet footer()}
		<button type="button" class="kl-btn" onclick={() => (open = false)}>Закрыть</button>
		<button type="button" class="kl-btn kl-btn-primary" onclick={() => void handleCopy()}>
			Копировать ссылку
		</button>
	{/snippet}
</Modal>
