/* =========================================================
 * 任务扫描配置弹窗（独立模块）
 * - 依赖 index.html 提供的全局运行时能力：
 *     apiFetch(url, options)  带鉴权与 401 重试的 fetch 封装
 *     showToast(message, type)  全局消息提示
 *     taskMap  Map<taskId, task>  用于取任务名称
 * - 对外仅暴露两个全局函数：
 *     openScanCfgModal(taskId)   任务卡片按钮 onclick 调用
 *     closeScanCfgModal()        ESC 关闭时由 index.html 调用
 * ========================================================= */

(function () {
  'use strict';

  const MODAL_HTML = `
  <!-- 任务扫描配置弹窗（由 scan-cfg.js 注入） -->
  <div id="scanCfgModal" class="modal-mask">
    <div class="modal">

      <div class="modal-header">
        <span id="scanCfgTitle">📋 扫描配置</span>
        <button class="modal-close" id="scanCfgCloseBtn" aria-label="关闭扫描配置">✕</button>
      </div>

      <div class="modal-body">
        <div class="scan-cfg-tip">配置列表来自任务的设备实例，仅可修改文件源路径、是否删除源文件与文件匹配正则：</div>
        <div id="scan-cfg-list">
          <div class="loading">加载中...</div>
        </div>
      </div>

      <div class="modal-footer">
        <button class="btn-cancel" id="scanCfgCancelBtn">取消</button>
        <button class="btn-save" id="scanCfgSaveBtn">保存扫描配置</button>
      </div>

    </div>
  </div>`;

  let scanCfgTaskId = null;      // 当前编辑的任务 ID
  let scanCfgOriginals = null;   // 原始配置（用于对比是否有修改）

  // ========== 对外暴露的全局函数 ==========

  // 打开扫描配置弹窗
  window.openScanCfgModal = function (taskId) {
    scanCfgTaskId = taskId;
    const task = (typeof taskMap !== 'undefined') ? taskMap.get(taskId) : null;
    document.getElementById('scanCfgTitle').textContent = `📋 扫描配置 #${taskId} ${task?.name || ''}`;
    document.getElementById('scanCfgModal').classList.add('show');
    loadScanCfgs(taskId);
  };

  window.closeScanCfgModal = function () {
    scanCfgTaskId = null;
    scanCfgOriginals = null;
    document.getElementById('scanCfgModal').classList.remove('show');
  };

  // ========== 内部实现（模块私有） ==========

  // 拉取任务的扫描配置列表
  async function loadScanCfgs(taskId) {
    const listEl = document.getElementById('scan-cfg-list');
    listEl.innerHTML = '<div class="loading">加载中...</div>';
    try {
      const res = await apiFetch(`/api/v1/tasks/${taskId}/fileCopyCfgs`, { cache: 'no-store' });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const json = await res.json();
      const cfgs = (json.data && Array.isArray(json.data.data))
        ? json.data.data
        : (Array.isArray(json.data) ? json.data : []);
      scanCfgOriginals = JSON.parse(JSON.stringify(cfgs));
      renderScanCfgs(cfgs, listEl);
    } catch (e) {
      listEl.innerHTML = `<div class="error">扫描配置加载失败：${e.message}</div>`;
    }
  }

  // 渲染扫描配置卡片
  function renderScanCfgs(cfgs, listEl) {
    if (!cfgs || !cfgs.length) {
      listEl.innerHTML = '<div class="no-files">当前任务暂无设备实例</div>';
      return;
    }
    listEl.innerHTML = cfgs.map(c => scanCfgCardHtml(c)).join('');
  }

  // 单条配置卡片 HTML（设备实例只读，仅可编辑扫描相关字段）
  function scanCfgCardHtml(c = {}) {
    return `
      <div class="scan-cfg-card" data-id="${c.id ?? ''}">
        <div class="scan-cfg-header">
          <span class="scan-cfg-title">#${c.id ?? ''} ${escapeHtml(c.name ?? '')}</span>
        </div>
        <div class="group-fields">
          <div class="group-field span-2">
            <label>文件源路径</label>
            <input type="text" class="s-src" value="${escapeHtml(c.fileSourcePath ?? '')}" placeholder="如 /data/images" />
          </div>
          <div class="group-field span-2">
            <label>文件匹配正则</label>
            <input type="text" class="s-regex" value="${escapeHtml(c.fileRegex ?? '')}" placeholder="如 .*\\.jpg$" />
          </div>
          <div class="group-field">
            <label>是否删除源文件</label>
            <div class="scan-cfg-switch">
              <label class="switch">
                <input type="checkbox" class="s-del" ${c.isDelSourceFile ? 'checked' : ''} />
                <span class="switch-slider"></span>
              </label>
              <span class="switch-state">${c.isDelSourceFile ? '删除' : '保留'}</span>
            </div>
          </div>
        </div>
      </div>
    `;
  }

  // HTML 属性转义，防止特殊字符破坏 value
  function escapeHtml(s) {
    return String(s).replace(/&/g, '&amp;').replace(/"/g, '&quot;')
      .replace(/</g, '&lt;').replace(/>/g, '&gt;');
  }

  // 收集并校验所有配置（基于原始数据合并可编辑字段）
  function collectScanCfgs() {
    if (!scanCfgOriginals || !scanCfgOriginals.length) return [];
    const byId = new Map(scanCfgOriginals.map(c => [c.id, c]));
    const cfgs = [];
    const cards = document.querySelectorAll('#scan-cfg-list .scan-cfg-card');
    for (const card of cards) {
      const id = Number(card.dataset.id);
      const orig = byId.get(id);
      if (!orig) continue;

      const fileSourcePath = card.querySelector('.s-src').value.trim();
      const fileRegex = card.querySelector('.s-regex').value.trim();
      const isDelSourceFile = card.querySelector('.s-del').checked;

      if (!fileSourcePath) {
        showToast('文件源路径不能为空', 'failed');
        card.querySelector('.s-src').focus();
        return null;
      }
      if (fileRegex) {
        try {
          new RegExp(fileRegex);
        } catch (e) {
          showToast(`正则表达式无效：${e.message}`, 'failed');
          card.querySelector('.s-regex').focus();
          return null;
        }
      }
      cfgs.push({
        ...orig,
        fileSourcePath,
        fileRegex,
        isDelSourceFile
      });
    }
    return cfgs;
  }

  // 保存扫描配置
  async function saveScanCfgs() {
    if (scanCfgTaskId == null) return;

    const cfgs = collectScanCfgs();
    if (cfgs === null) return; // 校验失败

    if (JSON.stringify(cfgs) === JSON.stringify(scanCfgOriginals || [])) {
      showToast('没有需要保存的修改', 'info');
      closeScanCfgModal();
      return;
    }

    try {
      const res = await apiFetch(`/api/v1/tasks/${scanCfgTaskId}/fileCopyCfgs`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(cfgs)
      });
      const json = await res.json();

      if (json?.code === 0) {
        showToast('扫描配置保存成功', 'success');
        closeScanCfgModal();
      } else {
        showToast(`保存失败：${json?.msg || json?.message || '未知错误'}`, 'failed');
      }
    } catch (e) {
      showToast(`保存失败：${e.message}`, 'failed');
    }
  }

  // ========== 模块初始化：注入弹窗 DOM 并注册事件 ==========

  function init() {
    document.body.insertAdjacentHTML('beforeend', MODAL_HTML);

    const modalEl = document.getElementById('scanCfgModal');
    // 点击遮罩关闭
    modalEl.addEventListener('click', (e) => {
      if (e.target.id === 'scanCfgModal') {
        closeScanCfgModal();
      }
    });
    // 头部关闭 / 取消 / 保存按钮
    document.getElementById('scanCfgCloseBtn').addEventListener('click', closeScanCfgModal);
    document.getElementById('scanCfgCancelBtn').addEventListener('click', closeScanCfgModal);
    document.getElementById('scanCfgSaveBtn').addEventListener('click', saveScanCfgs);

    // 开关状态文字联动（卡片为动态渲染，使用事件委托）
    const listEl = document.getElementById('scan-cfg-list');
    listEl.addEventListener('change', (e) => {
      if (e.target.classList.contains('s-del')) {
        const stateEl = e.target.closest('.scan-cfg-switch')?.querySelector('.switch-state');
        if (stateEl) stateEl.textContent = e.target.checked ? '删除' : '保留';
      }
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
