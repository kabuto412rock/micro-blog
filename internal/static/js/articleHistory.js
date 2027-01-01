// 拖動時先顯示版本與日期，放開後再載入。沒有 JavaScript 時可使用下方的版本連結。
(function () {
  var slider = document.querySelector(".history-slider");
  if (!slider) return;
  var range = slider.querySelector("input");
  var output = slider.querySelector("output");
  var links = document.querySelectorAll(".history-timeline a");
  slider.hidden = false;

  function selected() {
    return links[Number(range.value)];
  }
  // 從其他頁返回時，瀏覽器可能保留拖動後的位置
  window.addEventListener("pageshow", function () {
    range.value = range.defaultValue;
    show();
  });
  function show() {
    output.textContent = selected().dataset.label;
    range.setAttribute("aria-valuetext", selected().dataset.label);
  }
  range.addEventListener("input", show);
  range.addEventListener("change", function () {
    if (range.value !== range.defaultValue) window.location.assign(selected().href);
  });
})();
