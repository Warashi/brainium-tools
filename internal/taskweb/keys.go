package taskweb

// keysScript は一覧で task の行を選び、その場で開く。script は一覧の末
// 尾に置き、行が揃ってから動かす。行の中身は task の
// ページを取ってきて .detail を写すので、開くための別の出口は要らない。
const keysScript = `<dialog id="keys"><table>
<tr><th>j / k</th><td>次の行・前の行を選ぶ</td></tr>
<tr><th>Enter</th><td>選んだ行をその場で開く・閉じる(行のクリックも同じ)</td></tr>
<tr><th>o</th><td>選んだ task のページへ行く</td></tr>
<tr><th>c</th><td>capture の入力を開く(書き込みが有効なとき)</td></tr>
<tr><th>?</th><td>この表を出す・消す</td></tr>
</table></dialog>
<script>
(() => {
  const link = li => li.querySelector(':scope > a[href^="/task/"]');
  const rows = () => [...document.querySelectorAll('li')].filter(li => link(li) && li.offsetParent);
  let cur = null;
  const select = li => {
    if (cur) cur.classList.remove('sel');
    cur = li;
    li.classList.add('sel');
    li.scrollIntoView({block: 'nearest'});
  };
  const move = d => {
    const r = rows();
    if (!r.length) return;
    const i = r.indexOf(cur);
    select(r[i < 0 ? (d > 0 ? 0 : r.length - 1) : Math.max(0, Math.min(r.length - 1, i + d))]);
  };
  const toggle = async li => {
    const open = li.querySelector(':scope > .detail');
    if (open) { open.remove(); return; }
    if (li.dataset.loading) return;
    li.dataset.loading = '1';
    try {
      const res = await fetch(link(li).href);
      if (!res.ok) return;
      const detail = new DOMParser().parseFromString(await res.text(), 'text/html').querySelector('.detail');
      if (!detail) return;
      // 行から操作したら task のページへ移らず一覧に戻す
      detail.querySelectorAll('input[name=back]').forEach(i => { i.value = '/'; });
      li.append(document.importNode(detail, true));
    } finally {
      delete li.dataset.loading;
    }
  };
  const keys = document.getElementById('keys');
  document.addEventListener('keydown', e => {
    if (e.ctrlKey || e.metaKey || e.altKey || /^(A|BUTTON|INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
    switch (e.key) {
      case 'j': move(1); break;
      case 'k': move(-1); break;
      case 'Enter': if (cur) toggle(cur); break;
      case 'o': if (cur) location.href = link(cur).href; break;
      case 'c': {
        const capture = document.getElementById('capture');
        if (!capture) return;
        capture.open = true;
        capture.querySelector('input').focus();
        break;
      }
      case '?': keys.open ? keys.close() : keys.showModal(); break;
      default: return;
    }
    e.preventDefault();
  });
  // 操作して一覧を読み直した後も、同じ位置の行を選んでおく
  document.addEventListener('submit', () => {
    const i = rows().indexOf(cur);
    if (i >= 0) sessionStorage.setItem('sel', i);
  });
  const kept = sessionStorage.getItem('sel');
  sessionStorage.removeItem('sel');
  if (kept !== null) {
    const r = rows();
    if (r.length) select(r[Math.min(kept, r.length - 1)]);
  }
  document.addEventListener('click', e => {
    const li = e.target.closest('li');
    if (!li || !link(li) || e.target.closest('a, .detail')) return;
    select(li);
    toggle(li);
  });
})();
</script>`
