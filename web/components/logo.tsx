/** 14 katak — 14 hudud, uch rang — ballning uch pog'onasi. 0 — bo'sh joy. Xuddi shu shakl app/icon.svg da ham bor. */
const CELLS = [1, 1, 2, 0, 1, 2, 2, 3, 2, 2, 3, 3, 0, 3, 3, 3];

export const Logo = () => (
  <svg className="logo" viewBox="0 0 53 53" aria-hidden="true">
    {CELLS.map((tone, i) => tone > 0 && <rect key={i} x={(i % 4) * 14} y={Math.floor(i / 4) * 14} width="11" height="11" rx="1" data-cell={tone} />)}
  </svg>
);
