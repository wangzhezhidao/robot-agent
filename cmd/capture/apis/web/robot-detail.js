(function () {
  "use strict";

  const params = new URLSearchParams(location.search);
  const robotId = params.get("robotId");
  const title = document.getElementById("detailTitle");
  const status = document.getElementById("detailStatus");
  const statusDot = document.querySelector(".status-dot");
  const robotFields = document.getElementById("robotFields");
  const cameraView = document.getElementById("cameraView");
  const observationJson = document.getElementById("observationJson");
  const episodeList = document.getElementById("episodeList");
  const infoButton = document.getElementById("infoButton");
  const infoModal = document.getElementById("infoModal");
  const infoModalClose = document.getElementById("infoModalClose");
  const recordButton = document.getElementById("recordButton");
  const recordLabel = document.getElementById("recordLabel");

  let recording = false;
  let pendingRecord = false;
  let cachedEpisodes = [];
  let liveEpisode = null;

  function escapeHtml(value) {
    const div = document.createElement("div");
    div.textContent = value == null ? "" : String(value);
    return div.innerHTML;
  }

  function number(value) {
    const n = Number(value);
    return Number.isFinite(n) ? n.toFixed(3) : "-";
  }

  function field(label, value) {
    return `<div class="detail-field"><strong>${escapeHtml(label)}</strong>${escapeHtml(value)}</div>`;
  }

  function jsonText(value) {
    return JSON.stringify(value, null, 2);
  }

  function renderObservation(item) {
    observationJson.textContent = jsonText(item);
  }

  function formatTime(value) {
    if (!value) return "-";
    const date = new Date(value);
    return Number.isNaN(date.getTime())
      ? String(value)
      : date.toLocaleString("zh-CN", { hour12: false });
  }

  function renderEpisodes(episodes) {
    if (!episodes.length && !recording) {
      episodeList.innerHTML = '<div class="empty">暂无 episode 数据</div>';
      return;
    }
    const items = episodes.map(function (episode) {
      const tags = [
        episode.task ? `任务：${episode.task}` : "",
        episode.frames != null ? `帧：${episode.frames}` : "",
        episode.videoFrames != null ? `视频帧：${episode.videoFrames}` : "",
      ].filter(Boolean);
      return `
        <article class="episode-item${episode.bad ? " episode-bad" : ""}">
          <div class="episode-id" title="${escapeHtml(episode.id)}">${escapeHtml(episode.id)}</div>
          <div class="episode-meta">
            <span>${escapeHtml(formatTime(episode.startedAt))}</span>
            ${tags.map(function (tag) { return `<span>${escapeHtml(tag)}</span>`; }).join("")}
            ${episode.bad ? '<span class="badge-bad">异常</span>' : '<span class="badge-ok">正常</span>'}
          </div>
        </article>
      `;
    }).join("");
    episodeList.innerHTML = activeEpisode() + items;
  }

  // 录制中的 episode 只有在停止后才会落盘、出现在列表里，所以先单独显示一行。
  function activeEpisode() {
    if (!recording) return "";
    const live = liveEpisode || {};
    return `
      <article class="episode-item episode-live">
        <div class="episode-id" title="${escapeHtml(live.episodeId || "")}">${escapeHtml(live.episodeId || "录制中")}</div>
        <div class="episode-meta">
          <span>${escapeHtml(formatTime(live.startedAt))}</span>
          <span>帧：${live.frames || 0}</span>
          <span>视频帧：${live.videoFrames || 0}</span>
          <span class="badge-live">录制中</span>
        </div>
      </article>
    `;
  }

  async function loadEpisodes() {
    try {
      const response = await fetch("/api/episodes", { cache: "no-store" });
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`);
      }
      const payload = await response.json();
      const all = Array.isArray(payload) ? payload : (payload.data || []);
      cachedEpisodes = robotId
        ? all.filter(function (episode) { return episode.robotId === robotId; })
        : all;
      renderEpisodes(cachedEpisodes);
    } catch (error) {
      episodeList.innerHTML = `<div class="error">Episodes 加载失败：${escapeHtml(error.message)}</div>`;
    }
  }

  function setRecording(active, episode) {
    recording = !!active;
    liveEpisode = recording ? (episode || {}) : null;
    recordButton.classList.toggle("recording", recording);
    recordButton.title = recording ? "停止录制并保存 episode" : "开始录制，机器人开始上报数据";
    recordLabel.textContent = recording ? "停止" : "开始";
    renderEpisodes(cachedEpisodes);
  }

  async function toggleRecording() {
    if (!robotId || pendingRecord) return;
    pendingRecord = true;
    recordButton.disabled = true;
    const start = !recording;
    try {
      const response = await fetch(
        `/api/v1/robots/${encodeURIComponent(robotId)}/record`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ start: start }),
          cache: "no-store"
        }
      );
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`);
      }
      // 录制状态也可能已由 WebSocket 送达，只有不一致时才覆盖它。
      if (recording !== start) {
        setRecording(start, start ? liveEpisode : null);
      }
      if (!start) {
        // episode 在停止时才落盘，稍后重取列表。
        window.setTimeout(loadEpisodes, 1200);
      }
    } catch (error) {
      status.textContent = "录制指令失败";
      statusDot.classList.add("error");
    } finally {
      pendingRecord = false;
      recordButton.disabled = false;
    }
  }

  async function loadDetail() {
    if (!robotId) {
      status.textContent = "缺少 robotId";
      statusDot.classList.add("error");
      return;
    }
    try {
      const response = await fetch(`/api/v1/robots/${encodeURIComponent(robotId)}`, { cache: "no-store" });
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`);
      }
      const payload = await response.json();
      const detail = payload.data || payload;
      const robot = detail.robot || {};
      title.textContent = `${robot.name || robot.robotId || robotId} - 机器人详情`;
      robotFields.innerHTML =
        field("机器人ID", robot.robotId || robotId) +
        field("名称", robot.name || "-") +
        field("IP地址", robot.ip || "-") +
        field("端口", robot.port || "-") +
        field("关节", Array.isArray(robot.jointNames) ? robot.jointNames.join("、") : "-") +
        field("相机", robot.hasCamera ? "有" : "无") +
        field("最大线速度", `${number(robot.maxLinear)} m/s`) +
        field("最大角速度", `${number(robot.maxAngular)} rad/s`);

      if (detail.observation) {
        renderObservation(detail.observation);
      }
      setRecording(!!detail.episode, detail.episode || null);
      recordButton.disabled = false;
      status.textContent = "已连接";
      statusDot.classList.remove("error");
    } catch (error) {
      status.textContent = "加载失败";
      statusDot.classList.add("error");
      robotFields.innerHTML = `<div class="error">${escapeHtml(error.message)}</div>`;
    }
  }

  function openInfoModal() {
    infoModal.hidden = false;
  }

  function closeInfoModal() {
    infoModal.hidden = true;
  }

  infoButton.addEventListener("click", openInfoModal);
  infoModalClose.addEventListener("click", closeInfoModal);
  recordButton.addEventListener("click", toggleRecording);
  infoModal.addEventListener("click", function (event) {
    if (event.target && event.target.dataset.close === "true") {
      closeInfoModal();
    }
  });
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape") {
      closeInfoModal();
    }
  });

  async function setCameraEnabled(enabled) {
    try {
      await fetch(
        `/api/v1/robots/${encodeURIComponent(robotId)}/camera?enabled=${enabled}`,
        { method: "POST", cache: "no-store" }
      );
    } catch (_) {
      // 摄像头启停失败不影响实时 WebSocket 订阅。
    }
  }

  function connectRealtime() {
    if (!robotId) return;
    const protocol = location.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(`${protocol}//${location.host}/api/v1/robots/ws`);
    socket.onopen = function () {
      status.textContent = "实时连接已建立";
      statusDot.classList.remove("error");
      socket.send(JSON.stringify({ robotId: robotId }));
    };
    socket.onmessage = function (event) {
      let payload;
      try {
        payload = JSON.parse(event.data);
      } catch (_) {
        return;
      }
      if (payload.type === "observation") {
        renderObservation(payload);
      }
      if (payload.type === "video") {
        cameraView.src = payload.jpegBase64
          ? `data:image/jpeg;base64,${payload.jpegBase64}`
          : "";
      }
      if (payload.type === "episode") {
        setRecording(payload.recording, payload);
        if (!payload.recording) {
          window.setTimeout(loadEpisodes, 1200);
        }
      }
    };
    socket.onerror = function () {
      status.textContent = "实时连接异常";
      statusDot.classList.add("error");
    };
    socket.onclose = function () {
      status.textContent = "实时连接已关闭";
      statusDot.classList.add("error");
    };
  }

  setCameraEnabled(true);
  window.addEventListener("beforeunload", function () {
    fetch(`/api/v1/robots/${encodeURIComponent(robotId)}/camera?enabled=false`, {
      method: "POST",
      keepalive: true
    }).catch(function () {});
  });
  loadDetail();
  loadEpisodes();
  window.setInterval(loadEpisodes, 15000);
  connectRealtime();
})();
