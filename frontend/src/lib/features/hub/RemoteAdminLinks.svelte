<script lang="ts">
	/**
	 * Кнопки быстрого перехода в веб-интерфейсы удалённого роутера (`keenloom ↗` и `Keenetic ↗`).
	 */
	let {
		ip,
		keenloomPort = 7780,
		ndmsPort = 80,
		targetName = '',
		stretch = false
	}: {
		ip: string;
		keenloomPort?: number;
		ndmsPort?: number;
		targetName?: string;
		stretch?: boolean;
	} = $props();
</script>

<a
	class="kl-btn kl-btn-sm no-underline {stretch ? 'flex-1' : ''}"
	href="http://{ip}:{keenloomPort || 7780}"
	target="_blank"
	rel="noopener noreferrer"
	title={targetName ? `Открыть keenloom на ${targetName}` : 'Открыть keenloom'}
>
	keenloom ↗
</a>
<a
	class="kl-btn kl-btn-sm no-underline {stretch ? 'flex-1' : ''}"
	href="http://{ip}:{ndmsPort || 80}"
	target="_blank"
	rel="noopener noreferrer"
	title={targetName ? `Открыть Keenetic на ${targetName}` : 'Открыть веб-интерфейс Keenetic'}
>
	Keenetic ↗
</a>
