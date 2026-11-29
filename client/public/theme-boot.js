// Тема до первой отрисовки: без вспышки светлого фона.
// Отдельный файл, а не inline-скрипт, потому что CSP разрешает только 'self'.
try {
  if (localStorage.getItem('rp-theme') === 'dark') {
    document.documentElement.dataset.theme = 'dark';
  }
} catch (error) {
  void error;
}
