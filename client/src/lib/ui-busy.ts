// Общий флаг «идёт эффект интерфейса».
//
// Живая карта опрашивает состояние раз в секунду и перерисовывает 100 автобусов
// (~200–250 мс главного потока). Если такой тик попадает в середину анимации
// смены темы, переход дёргается. На время эффекта опрос пропускается.

let busyUntil = 0;

export function markBusy(durationMs: number): void {
  busyUntil = Math.max(busyUntil, Date.now() + durationMs);
}

export function isBusy(): boolean {
  return Date.now() < busyUntil;
}
