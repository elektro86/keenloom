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

/**
 * Объединяет фоновые события до запроса. Пока вкладка скрыта, ждёт её
 * открытия. События во время запроса требуют ещё одного свежего снимка.
 */
export function createVisibleRefresh(fn: () => Promise<void>, delayMs = 250) {
	let timer: ReturnType<typeof setTimeout> | null = null;
	let pending = false;
	let running = false;

	function schedule() {
		pending = true;
		if (running || timer !== null) return;
		if (document.visibilityState !== 'visible') {
			document.addEventListener('visibilitychange', schedule, { once: true });
			return;
		}
		timer = setTimeout(async () => {
			timer = null;
			if (document.visibilityState !== 'visible') {
				schedule();
				return;
			}
			pending = false;
			running = true;
			try {
				await fn();
			} catch {
				// Следующее событие повторит фоновое чтение.
			} finally {
				running = false;
				if (pending) schedule();
			}
		}, delayMs);
	}

	function cancel() {
		pending = false;
		if (timer !== null) clearTimeout(timer);
		timer = null;
		if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', schedule);
	}

	return { schedule, cancel };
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
