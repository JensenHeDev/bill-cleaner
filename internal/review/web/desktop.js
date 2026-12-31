"use strict";

(() => {
  const exit = document.querySelector("#exit");
  if (location.pathname !== "/" && !location.pathname.startsWith("/review/")) return;
  const home = document.querySelector("#start-over");
  if (home) {
    if (location.pathname === "/") return; // CLI serve has no import endpoint.
    home.hidden = false;
    document.querySelector(".bar").classList.add("desktop-bar");
  }
  exit.hidden = false;
  exit.onclick = async () => {
    if (!window.confirm(tr("退出 Bill Cleaner 并停止本机服务？已保存的报告可在下次打开时继续复核。"))) return;
    try {
      const response = await fetch("/api/quit", {method: "POST", headers: {"X-Bill-Cleaner": "local"}});
      if (!response.ok) throw new Error();
      const end = document.createElement("main");
      end.className = "frame heading";
      end.textContent = tr("本机服务已停止，可以关闭此页。");
      document.body.replaceChildren(end);
    } catch {
      window.alert(tr("未能连接本机服务，请检查程序是否仍在运行。"));
    }
  };
})();
