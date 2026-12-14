/**
 * Создаёт debounced-обёртку вокруг функции с методом `.cancel()` для очистки при размонтировании.
 */
export function debounce<Args extends unknown[]>(
	fn: (...args: Args) => void,
	delayMs: number
): ((...args: Args) => void) & { cancel: () => void } {
	let timer: ReturnType<typeof setTimeout> | null = null;

	const wrapped = (...args: Args) => {
		if (timer) clearTimeout(timer);
		timer = setTimeout(() => {
			timer = null;
			fn(...args);
		}, delayMs);
	};

	wrapped.cancel = () => {
		if (timer) {
			clearTimeout(timer);
			timer = null;
		}
	};

	return wrapped;
}

export interface PollerOptions {
	/** Пропускать тик, когда вкладка браузера скрыта (по умолчанию true). */
	onlyWhenVisible?: boolean;
	/** Вызвать fn немедленно при start() (по умолчанию false). */
	immediate?: boolean;
}

export interface Poller {
	start(): void;
	stop(): void;
	/** Принудительно запустить один тик (с защитой от наложения). */
	trigger(): Promise<void>;
	readonly active: boolean;
}

/**
 * Безопасный периодический поллер для роутера с защитой от наложения медленных запросов (`inFlight`)
 * и автоматическим пропуском тиков в фоновой вкладке браузера.
 */
export function createPoller(
	fn: () => Promise<void> | void,
	intervalMs: number,
	opts: PollerOptions = {}
): Poller {
	const onlyWhenVisible = opts.onlyWhenVisible ?? true;
	let timer: ReturnType<typeof setInterval> | null = null;
	let inFlight = false;

	async function runOnce(): Promise<void> {
		if (inFlight) return;
		inFlight = true;
		try {
			await fn();
		} finally {
			inFlight = false;
		}
	}

	function start() {
		if (timer) return;
		if (opts.immediate) {
			void runOnce();
		}
		timer = setInterval(() => {
			if (onlyWhenVisible && typeof document !== 'undefined' && document.visibilityState !== 'visible') {
				return;
			}
			void runOnce();
		}, intervalMs);
	}

	function stop() {
		if (timer) {
			clearInterval(timer);
			timer = null;
		}
	}

	return {
		start,
		stop,
		trigger: runOnce,
		get active() {
			return timer !== null;
		}
	};
}
