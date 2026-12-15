(function () {
  "use strict";

  const list = document.getElementById("robotList");
  const count = document.getElementById("robotCount");
  const status = document.getElementById("refreshStatus");
  const statusDot = document.querySelector(".status-dot");
  const refreshButton = document.getElementById("refreshButton");

  function escapeHtml(value) {
    const div = document.createElement("div");
    div.textContent = value == null ? "" : String(value);
    return div.innerHTML;
  }

  function formatNumber(value) {
    const number = Number(value);
    return Number.isFinite(number) ? number.toFixed(2) : "-";
  }

  function render(robots) {
    count.textContent = `共 ${robots.length} 台机器人`;
    if (!robots.length) {
      list.innerHTML = '<div class="empty">当前没有机器人连接</div>';
      return;
    }

    list.innerHTML = robots.map(function (robot) {
      const joints = Array.isArray(robot.jointNames) && robot.jointNames.length
        ? robot.jointNames.join("、")
        : "-";
      return `
        <article class="task-card">
          <div>
            <a class="task-name robot-detail-link" href="/web/robot-detail.html?robotId=${encodeURIComponent(robot.robotId)}" target="_blank" rel="noopener noreferrer">${escapeHtml(robot.name || robot.robotId)}</a>
            <div class="task-desc">机器人ID：${escapeHtml(robot.robotId || "-")}</div>
            <div class="task-meta">
              <span>IP地址：${escapeHtml(robot.ip || "-")}</span>
              <span>端口：${escapeHtml(robot.port || "-")}</span>
              <span>关节：${escapeHtml(joints)}</span>
              <span class="badge-ok">相机：${robot.hasCamera ? "有" : "无"}</span>
              <span>线速度：${formatNumber(robot.maxLinear)} m/s</span>
              <span>角速度：${formatNumber(robot.maxAngular)} rad/s</span>
              <span class="badge-ok">在线</span>
            </div>
          </div>
        </article>
      `;
    }).join("");
  }

  async function loadRobots() {
    try {
      const response = await fetch("/api/v1/robots", { cache: "no-store" });
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`);
      }
      const payload = await response.json();
      const robots = Array.isArray(payload)
        ? payload
        : (Array.isArray(payload.data) ? payload.data : []);
      render(robots);
      status.textContent = `已刷新 ${new Date().toLocaleTimeString("zh-CN", { hour12: false })}`;
      statusDot.classList.remove("error");
    } catch (error) {
      list.innerHTML = `<div class="error">机器人列表加载失败：${escapeHtml(error.message)}</div>`;
      status.textContent = "刷新失败";
      statusDot.classList.add("error");
    }
  }

  refreshButton.addEventListener("click", loadRobots);
  loadRobots();
  window.setInterval(loadRobots, 30000);
})();
