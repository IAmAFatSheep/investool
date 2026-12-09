$(document).ready(function () {
  if ($("#ambush_workspace").length === 0) {
    return;
  }

  // ==================== 常量与存储键 ====================
  var STORAGE_KEYS = {
    regime: "investool_ambush_regime_v1",
    watchlist: "investool_ambush_watchlist_v1",
    journal: "investool_ambush_journal_v1",
    sop: "investool_ambush_sop_v1",
    capital: "investool_ambush_capital_v1",
  };

  var REGIMES = {
    crash: {
      name: "系统性杀跌期",
      maxTotal: 20,
      maxSingle: 10,
      hint: "严禁左侧抄底，仅做观察池筛选与排雷复盘",
    },
    bottom: {
      name: "冰点企稳 / 磨底期",
      maxTotal: 70,
      maxSingle: 25,
      hint: "黄金埋伏窗口，可按 3-4-3 节奏分批布局底仓",
    },
    rotation: {
      name: "震荡轮动 / 高低切",
      maxTotal: 60,
      maxSingle: 20,
      hint: "围绕未来 30~60 天催化日历与高位主线补涨做波段",
    },
    overheat: {
      name: "主升过热期",
      maxTotal: 30,
      maxSingle: 15,
      hint: "逐步兑现低位埋伏筹码，不再新开低位仓位",
    },
  };

  var SOP_ITEMS = [
    {
      group: "一、大盘与仓位前提",
      items: [
        { id: "sop_1", text: "已确认大盘非系统性放量杀跌期，且本次买入后总仓位未超环境上限" },
        { id: "sop_2", text: "单票仓位 ≤ 25%、单一行业合计仓位 ≤ 30%、持仓数控制在 3~5 只" },
      ],
    },
    {
      group: "二、排雷与真低位（赔率）",
      items: [
        { id: "sop_3", text: "已通过一票否决排雷：标准审计意见、无高负债+负现金流、非ST、近3月无大额解禁/密集减持" },
        { id: "sop_4", text: "股价处于近 1~3 年历史分位 < 35%，或自高点充分回撤且具备估值/股息防御垫" },
      ],
    },
    {
      group: "三、底部形态与资金（胜率）",
      items: [
        { id: "sop_5", text: "已横盘止跌至少 6~12 周不再创阶段新低，均线走平粘合，非下跌中继接飞刀" },
        { id: "sop_6", text: "盘面可见缩量见底 + 红肥绿瘦温和堆量/试盘线，或主力资金边际转正" },
      ],
    },
    {
      group: "四、催化与退出纪律（效率与风控）",
      items: [
        { id: "sop_7", text: "明确写下未来 30~60 天内的具体催化节点（政策/涨价/财报/展会/产业链映射）" },
        { id: "sop_8", text: "已按以损定仓测算 3-4-3 分批计划，单笔最大亏损 ≤ 总资金 2%，并设好结构止损与 20~30 日时间止损" },
      ],
    },
  ];

  // ==================== 工具函数 ====================
  function escHtml(str) {
    if (str === null || str === undefined) return "";
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function loadJson(key, fallback) {
    try {
      var raw = localStorage.getItem(key);
      if (!raw) return fallback;
      return JSON.parse(raw);
    } catch (e) {
      return fallback;
    }
  }

  var diskSyncTimer = null;
  function scheduleDiskSync() {
    if (diskSyncTimer) clearTimeout(diskSyncTimer);
    diskSyncTimer = setTimeout(function () {
      var payload = {
        regime: currentRegimeKey,
        capital: Number($("#calc_total_capital").val() || savedCapital || 500000),
        watchlist: watchlist,
        journal: journal,
        sop: sopState,
      };
      $.ajax({
        url: "/ambush/state",
        type: "post",
        contentType: "application/json",
        data: JSON.stringify(payload),
        success: function (res) {
          if (res && !res.Error && $("#desktop_sync_status").length > 0) {
            var now = new Date();
            var hh = String(now.getHours()).padStart(2, "0");
            var mm = String(now.getMinutes()).padStart(2, "0");
            var ss = String(now.getSeconds()).padStart(2, "0");
            $("#desktop_sync_status").text("本地数据已保存 (" + hh + ":" + mm + ":" + ss + ") · " + (res.FilePath || ""));
          }
        },
      });
    }, 300);
  }

  function saveJson(key, val) {
    try {
      localStorage.setItem(key, JSON.stringify(val));
    } catch (e) {
      // ignore quota errors
    }
    if (typeof watchlist !== "undefined") {
      scheduleDiskSync();
    }
  }

  function todayStr() {
    var d = new Date();
    var m = String(d.getMonth() + 1).padStart(2, "0");
    var day = String(d.getDate()).padStart(2, "0");
    return d.getFullYear() + "-" + m + "-" + day;
  }

  function addDaysStr(days) {
    var d = new Date();
    d.setDate(d.getDate() + days);
    var m = String(d.getMonth() + 1).padStart(2, "0");
    var day = String(d.getDate()).padStart(2, "0");
    return d.getFullYear() + "-" + m + "-" + day;
  }

  function diffCalendarDays(dateStr) {
    if (!dateStr) return null;
    var target = new Date(dateStr + "T00:00:00");
    if (isNaN(target.getTime())) return null;
    var now = new Date();
    var today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    return Math.round((target.getTime() - today.getTime()) / (1000 * 60 * 60 * 24));
  }

  // 估算自 entryDate 至今日的交易日数（排除周末）
  function estimateTradingDaysSince(entryDateStr) {
    if (!entryDateStr) return 0;
    var start = new Date(entryDateStr + "T00:00:00");
    if (isNaN(start.getTime())) return 0;
    var now = new Date();
    var end = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    if (start > end) return 0;
    var count = 0;
    var cur = new Date(start.getTime());
    while (cur <= end) {
      var dow = cur.getDay();
      if (dow !== 0 && dow !== 6) count++;
      cur.setDate(cur.getDate() + 1);
    }
    return count;
  }

  function fmtNum(v, digits) {
    if (v === null || v === undefined || isNaN(Number(v))) return "--";
    return Number(v).toFixed(digits === undefined ? 2 : digits);
  }

  function gradeBadgeHtml(report) {
    if (report.vetoed || report.grade === "规避") {
      return '<span class="grade-badge grade-VETO">规避</span>';
    }
    return '<span class="grade-badge grade-' + escHtml(report.grade) + '">' + escHtml(report.grade) + "级</span>";
  }

  function poolTagHtml(poolType) {
    var cls = "";
    if (poolType.indexOf("C池") !== -1) cls = "pool-c";
    else if (poolType.indexOf("A池") !== -1) cls = "pool-a";
    else if (poolType.indexOf("B池") !== -1) cls = "pool-b";
    else if (poolType.indexOf("规避") !== -1) cls = "danger";
    return '<span class="pill-tag ' + cls + '">' + escHtml(poolType) + "</span>";
  }

  function openLoading(msg) {
    $("#model_header").text(msg || "处理中，请稍候...");
    var modalEl = $("#load_modal");
    var inst = M.Modal.getInstance(modalEl[0]) || M.Modal.init(modalEl[0], { dismissible: false });
    inst.options.dismissible = false;
    inst.open();
  }

  function closeLoading() {
    var modalEl = $("#load_modal");
    var inst = M.Modal.getInstance(modalEl[0]);
    if (inst) inst.close();
  }

  function showErr(msg) {
    $("#err_msg").text(msg || "请求失败");
    var modalEl = $("#error_modal");
    var inst = M.Modal.getInstance(modalEl[0]) || M.Modal.init(modalEl[0]);
    inst.open();
  }

  function switchMainTab(tabId) {
    var tabsEl = document.getElementById("ambush_main_tabs");
    var inst = M.Tabs.getInstance(tabsEl);
    if (inst) {
      inst.select(tabId);
    }
  }

  function buildCuratedWatchlist() {
    return [
      {
        id: "cn_601117",
        code: "601117.SH",
        name: "中国化学",
        industry: "化学工程",
        pool: "A池·景气反转",
        stage: "底仓30%",
        position: 15,
        catalyst: "12月全年新签合同公告 + 央企高分红与年报业绩验证",
        catalystDate: addDaysStr(18),
        entryDate: addDaysStr(-9),
        buyZone: "6.60~7.00",
        price: 6.9,
        stopLoss: 6.35,
        target1: 8.3,
        thesis: "PE 6.5x / PB 0.59x 深度破净、股息率 4.58%；2026Q3 单季扣非 +12.92% 拐点初现，前三季经营现金流转正 +8.78 亿。",
      },
      {
        id: "cn_600309",
        code: "600309.SH",
        name: "万华化学",
        industry: "基础化工",
        pool: "C池·底部放量",
        stage: "底仓30%",
        position: 15,
        catalyst: "MDI 价格周期筑底回暖 + 乙烯二期及新材料项目投产放量",
        catalystDate: addDaysStr(22),
        entryDate: addDaysStr(-3),
        buyZone: "69.00~72.50",
        price: 71.8,
        stopLoss: 65.8,
        target1: 88.0,
        thesis: "化工周期底部区间横盘收敛，近5日均量较前期地量放大约1.92倍且放量偏阳，呈典型底部放量资金吸筹启动特征。",
      },
      {
        id: "cn_600031",
        code: "600031.SH",
        name: "三一重工",
        industry: "工程机械",
        pool: "C池·底部放量",
        stage: "底仓30%",
        position: 12,
        catalyst: "挖掘机内销企稳回升 + 海外市场高毛利订单交付催化",
        catalystDate: addDaysStr(26),
        entryDate: addDaysStr(-2),
        buyZone: "16.70~17.60",
        price: 17.45,
        stopLoss: 15.9,
        target1: 21.5,
        thesis: "股价处于长周期低位箱体且均线粘合走平，近期持续温和放量收阳（量比1.76x），具备底部放量突破与出海业绩弹性。",
      },
      {
        id: "cn_600406",
        code: "600406.SH",
        name: "国电南瑞",
        industry: "电网设备",
        pool: "A池·景气反转",
        stage: "底仓30%",
        position: 15,
        catalyst: "岁末年初国网年度招标 + 项目集中验收结算回款确认",
        catalystDate: addDaysStr(25),
        entryDate: addDaysStr(-11),
        buyZone: "21.80~22.80",
        price: 22.73,
        stopLoss: 20.9,
        target1: 27.2,
        thesis: "国网 H1 投资 +12.6%、“十五五”4 万亿电网投入明确；H1 营收 +14.54%，估值较参考值折价 21.4%。",
      },
      {
        id: "cn_300760",
        code: "300760.SZ",
        name: "迈瑞医疗",
        industry: "医疗器械",
        pool: "B池·事件/高低切",
        stage: "底仓30%",
        position: 12,
        catalyst: "年末医院设备更新招采落地 + 2026 年度业绩预告窗口",
        catalystDate: addDaysStr(32),
        entryDate: addDaysStr(-7),
        buyZone: "160.00~168.00",
        price: 167.3,
        stopLoss: 154.0,
        target1: 202.0,
        thesis: "长周期深度回撤后较参考值折价 28.1%；2026H1 经营现金流 48.77 亿 (+24.35%) 高于归母净利，高现金流支撑高低切修复。",
      },
      {
        id: "cn_600036",
        code: "600036.SH",
        name: "招商银行",
        industry: "银行",
        pool: "防御池·高息低波",
        stage: "确认70%",
        position: 15,
        catalyst: "1月中下旬 2026 年度业绩快报 + 险资年末高股息配置窗口",
        catalystDate: addDaysStr(38),
        entryDate: addDaysStr(-16),
        buyZone: "40.80~42.50",
        price: 42.45,
        stopLoss: 39.2,
        target1: 48.8,
        thesis: "PB 0.93x 破净、股息率 4.75%，不良率 0.94%、核心一级资本充足率 14.07%，高息低波防御底仓首选。",
      },
      {
        id: "cn_600690",
        code: "600690.SH",
        name: "海尔智家",
        industry: "家用电器",
        pool: "A池·景气反转",
        stage: "观察哨",
        position: 12,
        catalyst: "消费以旧换新政策延续 + 年报高分红预案窗口",
        catalystDate: addDaysStr(42),
        entryDate: "",
        buyZone: "19.60~20.50",
        price: 20.33,
        stopLoss: 18.8,
        target1: 24.5,
        thesis: "PE 10.6x / 股息率 5.71% 底部安全垫极厚，经营现金流 97.52 亿；等待海外利润率与终端动销企稳信号确认后切入。",
      },
      {
        id: "cn_300750",
        code: "300750.SZ",
        name: "宁德时代",
        industry: "电池储能",
        pool: "A池·景气反转",
        stage: "观察哨",
        position: 12,
        catalyst: "全球储能出货放量 + 年报单位净利修复与现金流验证",
        catalystDate: addDaysStr(45),
        entryDate: "",
        buyZone: "268.00~278.00",
        price: 277.0,
        stopLoss: 254.0,
        target1: 335.0,
        thesis: "PE 15.1x / 股息率 3.02% 较参考值折价 22%；2026 前三季归母 645.3 亿、经营现金流 616.25 亿。",
      },
      {
        id: "cn_000400",
        code: "000400.SZ",
        name: "许继电气",
        industry: "特高压设备",
        pool: "B池·事件/高低切",
        stage: "观察哨",
        position: 10,
        catalyst: "特高压直流项目集中交付确认 + 2027 年国网首批特高压招标",
        catalystDate: addDaysStr(28),
        entryDate: "",
        buyZone: "21.20~22.30",
        price: 22.21,
        stopLoss: 20.2,
        target1: 26.8,
        thesis: "市值 226 亿弹性适中，H1 利润承压已充分消化；科技硬件退潮后的电网基建高低切弹性标的。",
      },
      {
        id: "cn_600941",
        code: "600941.SH",
        name: "中国移动",
        industry: "通信运营",
        pool: "防御池·高息低波",
        stage: "观察哨",
        position: 10,
        catalyst: "2026 全年自由现金流与派息率指引披露",
        catalystDate: addDaysStr(50),
        entryDate: "",
        buyZone: "98.00~101.50",
        price: 101.4,
        stopLoss: 94.5,
        target1: 115.0,
        thesis: "股息率 4.65%，2026H1 自由现金流 539 亿（同比 +111.6%）强势覆盖分红；适合震荡期回踩箱体下沿配置。",
      },
    ];
  }

  // ==================== 状态初始化 ====================
  var currentRegimeKey = loadJson(STORAGE_KEYS.regime, "bottom");
  if (!REGIMES[currentRegimeKey]) currentRegimeKey = "bottom";

  var watchlist = loadJson(STORAGE_KEYS.watchlist, null);
  if (!Array.isArray(watchlist) || watchlist.length === 0 || (watchlist[0] && String(watchlist[0].id || "").indexOf("demo_") === 0)) {
    watchlist = buildCuratedWatchlist();
    saveJson(STORAGE_KEYS.watchlist, watchlist);
  }
  var journal = loadJson(STORAGE_KEYS.journal, []);
  if (Array.isArray(journal)) {
    journal = journal.filter(function (x) {
      return x && String(x.name || "").indexOf("示例") === -1;
    });
  } else {
    journal = [];
  }
  var sopState = loadJson(STORAGE_KEYS.sop, {});
  var lastScreenReports = [];
  var lastDiagnoseReports = [];

  var savedCapital = loadJson(STORAGE_KEYS.capital, 500000);
  $("#calc_total_capital").val(savedCapital);

  // ==================== 一、大盘环境开关 ====================
  function renderRegimeBar() {
    var r = REGIMES[currentRegimeKey];
    $(".regime-card").removeClass("active");
    $('.regime-card[data-regime="' + currentRegimeKey + '"]').addClass("active");

    $("#regime_current_name").text(r.name);
    $("#regime_max_total").text(r.maxTotal + "%");

    var totalPlanned = 0;
    watchlist.forEach(function (item) {
      if (item.stage !== "观察哨") {
        totalPlanned += Number(item.position || 0);
      }
    });
    $("#regime_planned_total").text(totalPlanned.toFixed(0) + "%");

    var statusHtml = "";
    if (totalPlanned > r.maxTotal) {
      statusHtml = '<span class="pill-tag danger">超出当前市场上限(' + r.maxTotal + "%)，建议减仓</span>";
    } else if (totalPlanned > 0) {
      statusHtml = '<span class="pill-tag ok">仓位合规（剩余空间 ' + (r.maxTotal - totalPlanned).toFixed(0) + "%）</span>";
    } else {
      statusHtml = '<span class="pill-tag">当前为空仓/观察状态</span>';
    }
    $("#regime_planned_status").html(statusHtml);
  }

  $(document).on("click", ".regime-card", function () {
    currentRegimeKey = $(this).data("regime");
    saveJson(STORAGE_KEYS.regime, currentRegimeKey);
    renderRegimeBar();
    renderWatchlist();
    runPositionCalculator();
    M.toast({ html: "已切换至：" + REGIMES[currentRegimeKey].name + "（总仓位上限 " + REGIMES[currentRegimeKey].maxTotal + "%）" });
  });

  // ==================== 二、个股埋伏诊断 ====================
  $("#toggle_diag_advanced").click(function () {
    $("#diag_advanced_box").toggleClass("hide");
  });

  $(".diag-preset-btn").click(function () {
    var preset = $(this).data("preset");
    var $form = $("#ambush_diagnose_form");
    if (preset === "strict") {
      $form.find('[name="ambush_max_price_percentile"]').val(30);
      $form.find('[name="ambush_min_drawdown_from_high"]').val(30);
      $form.find('[name="ambush_max_ma_convergence"]').val(8);
      $form.find('[name="ambush_max_box_amplitude"]').val(30);
      $form.find('[name="ambush_min_volume_ratio"]').val(1.5);
      $form.find('[name="ambush_min_peak_volume_ratio"]').val(1.8);
      $form.find('[name="ambush_require_bottom_volume"]').prop("checked", false);
      $form.find('[name="ambush_require_positive_operate_cashflow"]').prop("checked", true);
      $form.find('[name="ambush_require_above_ma20"]').prop("checked", true);
      M.toast({ html: "已套用「标准严选」四层参数" });
    } else if (preset === "bottom_volume") {
      $form.find('[name="ambush_max_price_percentile"]').val(35);
      $form.find('[name="ambush_min_drawdown_from_high"]').val(25);
      $form.find('[name="ambush_max_ma_convergence"]').val(9);
      $form.find('[name="ambush_max_box_amplitude"]').val(35);
      $form.find('[name="ambush_recent_volume_days"]').val(5);
      $form.find('[name="ambush_min_volume_ratio"]').val(1.5);
      $form.find('[name="ambush_min_peak_volume_ratio"]').val(1.8);
      $form.find('[name="ambush_require_bottom_volume"]').prop("checked", true);
      $form.find('[name="ambush_require_positive_operate_cashflow"]').prop("checked", true);
      $form.find('[name="ambush_require_above_ma20"]').prop("checked", false);
      $("#diag_advanced_box").removeClass("hide");
      M.toast({ html: "已套用「底部近期放量」策略参数（分位≤35% / 近期量比≥1.5x）" });
    } else {
      $form.find('[name="ambush_max_price_percentile"]').val(45);
      $form.find('[name="ambush_min_drawdown_from_high"]').val(20);
      $form.find('[name="ambush_max_ma_convergence"]').val(12);
      $form.find('[name="ambush_max_box_amplitude"]').val(42);
      $form.find('[name="ambush_require_bottom_volume"]').prop("checked", false);
      $form.find('[name="ambush_require_positive_operate_cashflow"]').prop("checked", false);
      $form.find('[name="ambush_require_above_ma20"]').prop("checked", false);
      M.toast({ html: "已套用「反转宽容」四层参数" });
    }
    M.updateTextFields();
  });

  function renderReportCard(r, idx, source) {
    var quoteUrl =
      r.market && r.pure_code
        ? "http://quote.eastmoney.com/" + escHtml(r.market) + escHtml(r.pure_code) + ".html"
        : "#!";

    var vetoHtml = "";
    if (r.vetoed && r.veto_reasons && r.veto_reasons.length > 0) {
      vetoHtml =
        '<div class="veto-banner"><strong>触发一票否决排雷红线：</strong>' +
        escHtml(r.veto_reasons.join("；")) +
        "</div>";
    }

    var dimBar = function (title, score, max) {
      var pct = Math.max(0, Math.min(100, (score / max) * 100));
      return (
        '<div class="dim-bar-item">' +
        '<div class="dim-bar-head"><span>' + title + "</span><strong>" + fmtNum(score, 1) + " / " + max + "</strong></div>" +
        '<div class="dim-progress"><div class="dim-progress-fill" style="width:' + pct.toFixed(0) + '%"></div></div>' +
        "</div>"
      );
    };

    var checksRows = "";
    (r.checks || []).forEach(function (ck) {
      var statusBadge = ck.veto
        ? '<span class="pill-tag danger">一票否决</span>'
        : ck.passed
        ? '<span class="pill-tag ok">通过</span>'
        : '<span class="pill-tag warn">偏弱</span>';
      checksRows +=
        "<tr>" +
        "<td>" + escHtml(ck.layer) + "</td>" +
        "<td><strong>" + escHtml(ck.name) + "</strong></td>" +
        "<td>" + escHtml(ck.value) + "</td>" +
        "<td>" + statusBadge + "</td>" +
        '<td class="grey-text text-darken-1" style="white-space:normal;text-align:left;">' + escHtml(ck.tip) + "</td>" +
        "</tr>";
    });

    var inflowClass = r.main_inflow_20d > 0 ? "text-up" : r.main_inflow_20d < 0 ? "text-down" : "";
    var spaceClass = r.price_space > 0 ? "text-up" : r.price_space < 0 ? "text-down" : "";

    return (
      '<div class="report-card ' + (r.vetoed ? "vetoed" : "") + '">' +
      '<div class="report-header">' +
      "<div>" +
      '<a href="' + quoteUrl + '" target="_blank" style="font-size:1.18rem;font-weight:700;color:#263238;">' +
      escHtml(r.name) + " (" + escHtml(r.code) + ")</a> " +
      '<span class="pill-tag">' + escHtml(r.industry || "未分类") + "</span>" +
      poolTagHtml(r.pool_type || "") +
      '<div class="grey-text" style="font-size:0.82rem;margin-top:4px;">财报来源：' +
      escHtml(r.fina_report_name || "--") +
      " · 预约财报披露：" +
      escHtml(r.fina_appoint_publish_date || "--") +
      " · 市值：" +
      fmtNum(r.market_cap_yi, 1) +
      "亿</div>" +
      "</div>" +
      '<div class="report-score-box">' +
      '<span class="report-score-num">' + fmtNum(r.total_score, 1) + "</span>" +
      '<span class="grey-text" style="font-size:0.85rem;">/ 100</span>' +
      gradeBadgeHtml(r) +
      "</div>" +
      "</div>" +
      vetoHtml +
      '<div class="dim-bars">' +
      dimBar("第1层·排雷安全", r.safety_score, 25) +
      dimBar("第2层·真低位估值", r.valuation_score, 30) +
      dimBar("第3层·底部形态", r.structure_score, 25) +
      dimBar("第4层·资金催化", r.catalyst_flow_score, 20) +
      "</div>" +
      '<div class="metric-grid">' +
      '<div class="metric-cell"><div class="metric-label">最新价 / 历史分位</div><div class="metric-val">' +
      fmtNum(r.price, 2) + "元 / " + (r.has_price_history ? fmtNum(r.price_percentile, 1) + "%" : "--") + "</div></div>" +
      '<div class="metric-cell"><div class="metric-label">自高点回撤 / 折价空间</div><div class="metric-val ' + spaceClass + '">' +
      (r.has_price_history ? "-" + fmtNum(r.drawdown_from_high, 1) + "%" : "--") +
      " / " + (r.right_price > 0 ? (r.price_space >= 0 ? "+" : "") + fmtNum(r.price_space, 1) + "%" : "--") + "</div></div>" +
      '<div class="metric-cell"><div class="metric-label">底部箱体（振幅）</div><div class="metric-val">' +
      (r.has_price_history ? fmtNum(r.box_low, 2) + "~" + fmtNum(r.box_high, 2) + " (" + fmtNum(r.box_amplitude, 1) + "%)" : "--") + "</div></div>" +
      '<div class="metric-cell"><div class="metric-label">均线粘合 / MA20</div><div class="metric-val">' +
      (r.has_price_history ? fmtNum(r.ma_convergence, 2) + "% / " + fmtNum(r.ma20, 2) : "--") + "</div></div>" +
      '<div class="metric-cell"><div class="metric-label">5日 / 20日主力净流入</div><div class="metric-val ' + inflowClass + '">' +
      (r.has_main_inflow ? fmtNum(r.main_inflow_5d, 0) + " / " + fmtNum(r.main_inflow_20d, 0) + "万" : "暂无") + "</div></div>" +
      '<div class="metric-cell"><div class="metric-label">底部近期放量（量比 / 峰值）</div><div class="metric-val ' + (r.bottom_volume_matched ? "text-up" : "") + '">' +
      (r.has_volume_data ? fmtNum(r.volume_ratio, 2) + "x / " + fmtNum(r.peak_volume_ratio, 2) + "x (" + escHtml(r.volume_signal || "--") + ")" : "暂无日K量能") + "</div></div>" +
      '<div class="metric-cell"><div class="metric-label">参考止损 / 目标1 / 盈亏比</div><div class="metric-val">' +
      fmtNum(r.suggested_stop_loss, 2) + " / " + fmtNum(r.suggested_target_1, 2) + " (" + fmtNum(r.risk_reward_ratio, 2) + ":1)</div></div>" +
      "</div>" +
      '<div class="advice-box" style="margin-bottom:12px;"><strong>综合点评：</strong>' + escHtml(r.summary) + "</div>" +
      '<div class="ambush-inline-actions" style="margin-bottom:10px;">' +
      '<a class="btn-small waves-effect waves-light red darken-1 btn-import-to-wl" data-source="' + source + '" data-idx="' + idx + '">' +
      '<i class="material-icons left">bookmark_add</i>加入我的埋伏池</a>' +
      '<a class="btn-small waves-effect waves-light blue-grey darken-1 btn-send-to-calc" data-source="' + source + '" data-idx="' + idx + '">' +
      '<i class="material-icons left">calculate</i>带入 3-4-3 计算器</a>' +
      '<a class="btn-flat waves-effect ambush-small-btn grey lighten-4 btn-toggle-checks" data-target="checks_tbl_' + source + "_" + idx + '">展开/收起四层明细</a>' +
      "</div>" +
      '<div id="checks_tbl_' + source + "_" + idx + '" class="ambush-table-wrap hide">' +
      '<table class="striped centered"><thead><tr><th>层级</th><th>检查项</th><th>当前值</th><th>判定</th><th>策略参考说明</th></tr></thead><tbody>' +
      checksRows +
      "</tbody></table></div>" +
      "</div>"
    );
  }

  $("#ambush_diagnose_submit").click(function () {
    var kw = $.trim($("#ambush_keyword").val());
    if (!kw) {
      showErr("请填写股票代码或简称");
      return;
    }
    var $btn = $(this);
    $btn.addClass("disabled");
    openLoading("正在拉取财报、历史行情与主力资金数据并执行四层埋伏诊断...");
    $.ajax({
      url: "/ambush/diagnose",
      type: "post",
      data: $("#ambush_diagnose_form").serialize(),
      success: function (res) {
        $btn.removeClass("disabled");
        closeLoading();
        if (res.Error) {
          showErr(res.Error);
          return;
        }
        lastDiagnoseReports = res.Reports || [];
        var $container = $("#ambush_diagnose_results");
        $container.empty();
        if (lastDiagnoseReports.length === 0) {
          $container.html('<div class="ambush-card center-align grey-text">未找到对应股票数据，请检查代码或简称。</div>');
          return;
        }
        lastDiagnoseReports.forEach(function (r, idx) {
          $container.append(renderReportCard(r, idx, "diag"));
        });
      },
      error: function () {
        $btn.removeClass("disabled");
        closeLoading();
        showErr("网络请求失败，请检查服务是否正常运行或外部数据源是否可访问");
      },
    });
  });

  // 回车直接提交诊断
  $("#ambush_keyword").keypress(function (e) {
    if (e.which === 13) {
      e.preventDefault();
      $("#ambush_diagnose_submit").click();
    }
  });

  $(document).on("click", ".btn-toggle-checks", function () {
    var target = $(this).data("target");
    $("#" + target).toggleClass("hide");
  });

  // ==================== 三、批量低位埋伏选股 ====================
  $("#screen_preset_grid .preset-card").click(function () {
    $("#screen_preset_grid .preset-card").removeClass("active");
    $(this).addClass("active");
    var mode = $(this).data("mode");
    $("#screen_strategy_mode").val(mode);

    if (mode === "reversal") {
      $("#scr_filter_roe").val(8);
      $("#scr_filter_pb").val(0.5);
      $("#scr_filter_gxl").val(1.0);
      $("#scr_filter_cap").val(80);
      $("#scr_filter_debt").val(65);
      $("#scr_max_cap").val(0);
      $("#scr_min_cap_ambush").val(50);
      $("#scr_max_pct").val(35);
      $("#scr_min_dd").val(25);
      $("#scr_max_box").val(35);
      $("#scr_max_ma").val(8);
      $("#scr_min_space").val(0);
      $("#scr_max_hv").val(0.85);
      $("#scr_min_score").val(65);
      $("#scr_req_ma20").prop("checked", false);
      $("#scr_req_inflow").prop("checked", false);
      $("#scr_req_bottom_vol").prop("checked", false);
    } else if (mode === "bottom_volume") {
      $("#scr_filter_roe").val(5);
      $("#scr_filter_pb").val(0.4);
      $("#scr_filter_gxl").val(0.5);
      $("#scr_filter_cap").val(50);
      $("#scr_filter_debt").val(65);
      $("#scr_max_cap").val(0);
      $("#scr_min_cap_ambush").val(50);
      $("#scr_max_pct").val(35);
      $("#scr_min_dd").val(25);
      $("#scr_max_box").val(35);
      $("#scr_max_ma").val(9);
      $("#scr_min_space").val(-5);
      $("#scr_max_hv").val(0.9);
      $("#scr_min_score").val(60);
      $("#scr_recent_vol_days").val(5);
      $("#scr_min_vol_ratio").val(1.5);
      $("#scr_min_peak_vol_ratio").val(1.8);
      $("#scr_req_ma20").prop("checked", false);
      $("#scr_req_inflow").prop("checked", false);
      $("#scr_req_bottom_vol").prop("checked", true);
    } else if (mode === "rotation") {
      $("#scr_filter_roe").val(3);
      $("#scr_filter_pb").val(0.5);
      $("#scr_filter_gxl").val(0);
      $("#scr_filter_cap").val(50);
      $("#scr_filter_debt").val(65);
      $("#scr_max_cap").val(300);
      $("#scr_min_cap_ambush").val(50);
      $("#scr_max_pct").val(35);
      $("#scr_min_dd").val(30);
      $("#scr_max_box").val(30);
      $("#scr_max_ma").val(7);
      $("#scr_min_space").val(-10);
      $("#scr_max_hv").val(0.95);
      $("#scr_min_score").val(60);
      $("#scr_req_ma20").prop("checked", true);
      $("#scr_req_inflow").prop("checked", false);
      $("#scr_req_bottom_vol").prop("checked", false);
    } else if (mode === "dividend") {
      $("#scr_filter_roe").val(8);
      $("#scr_filter_pb").val(0.3);
      $("#scr_filter_gxl").val(3.0);
      $("#scr_filter_cap").val(100);
      $("#scr_filter_debt").val(60);
      $("#scr_max_cap").val(0);
      $("#scr_min_cap_ambush").val(100);
      $("#scr_max_pct").val(35);
      $("#scr_min_dd").val(15);
      $("#scr_max_box").val(25);
      $("#scr_max_ma").val(7);
      $("#scr_min_space").val(0);
      $("#scr_max_hv").val(0.65);
      $("#scr_min_score").val(65);
      $("#scr_req_ma20").prop("checked", false);
      $("#scr_req_inflow").prop("checked", false);
      $("#scr_req_bottom_vol").prop("checked", false);
    }
    M.updateTextFields();
    M.toast({ html: "已应用策略预设参数" });
  });

  $("#ambush_screen_submit").click(function () {
    var $btn = $(this);
    $btn.addClass("disabled");
    openLoading("正在全市场初筛并并发拉取历史K线、估值与主力资金进行四层评分，预计需 15~60 秒...");
    $.ajax({
      url: "/ambush/screen",
      type: "post",
      data: $("#ambush_screen_form").serialize(),
      success: function (res) {
        $btn.removeClass("disabled");
        closeLoading();
        if (res.Error) {
          showErr(res.Error);
          return;
        }
        var result = res.Result || { reports: [] };
        lastScreenReports = result.reports || [];

        $("#screen_stat_summary").text(
          "初筛 " +
            (result.total_scanned || 0) +
            " 只 → 深度评估 " +
            (result.evaluated || 0) +
            " 只 → 排雷剔除 " +
            (result.vetoed_count || 0) +
            " 只 → 命中 " +
            (result.matched || 0) +
            " 只"
        );

        var $tbody = $("#ambush_screen_table tbody");
        $tbody.empty();
        if (lastScreenReports.length === 0) {
          $tbody.html('<tr><td colspan="15" class="grey-text">当前门槛下未筛选到符合条件的低位标的，可适当放宽 ROE、历史分位或量比/最低评分门槛。</td></tr>');
        } else {
          lastScreenReports.forEach(function (r, idx) {
            var quoteUrl =
              r.market && r.pure_code
                ? "http://quote.eastmoney.com/" + escHtml(r.market) + escHtml(r.pure_code) + ".html"
                : "#!";
            var inflowCls = r.main_inflow_20d > 0 ? "text-up" : r.main_inflow_20d < 0 ? "text-down" : "";
            var spaceCls = r.price_space > 0 ? "text-up" : "";
            var volCell = r.has_volume_data
              ? (r.bottom_volume_matched
                  ? '<span class="pill-tag vol-hot">' + fmtNum(r.volume_ratio, 2) + "x 放量</span>"
                  : fmtNum(r.volume_ratio, 2) + "x")
              : "--";
            $tbody.append(
              "<tr>" +
                '<td><span class="stock-code-chip">' + escHtml(r.code || r.pure_code) + "</span></td>" +
                '<td><a target="_blank" href="' + quoteUrl + '"><strong>' + escHtml(r.name) + "</strong></a></td>" +
                "<td>" + escHtml(r.industry) + "</td>" +
                '<td><strong>' + fmtNum(r.total_score, 1) + "</strong></td>" +
                "<td>" + gradeBadgeHtml(r) + " " + poolTagHtml(r.pool_type || "") + "</td>" +
                "<td>" + fmtNum(r.price, 2) + "</td>" +
                "<td>" + (r.has_price_history ? fmtNum(r.price_percentile, 1) + "%" : "--") + "</td>" +
                '<td class="' + spaceCls + '">' + (r.right_price > 0 ? (r.price_space >= 0 ? "+" : "") + fmtNum(r.price_space, 1) + "%" : "--") + "</td>" +
                "<td>" + (r.has_price_history ? fmtNum(r.box_amplitude, 1) + "%" : "--") + "</td>" +
                "<td>" + (r.has_price_history ? fmtNum(r.ma_convergence, 2) + "%" : "--") + "</td>" +
                "<td>" + volCell + "</td>" +
                '<td class="' + inflowCls + '">' + (r.has_main_inflow ? fmtNum(r.main_inflow_20d, 0) : "--") + "</td>" +
                "<td>" + escHtml(r.fina_appoint_publish_date || "--") + "</td>" +
                "<td>" + fmtNum(r.suggested_stop_loss, 2) + " / " + fmtNum(r.risk_reward_ratio, 2) + ":1</td>" +
                "<td>" +
                '<a class="btn-flat ambush-small-btn blue-text btn-screen-detail" data-idx="' + idx + '">详情</a>' +
                '<a class="btn-flat ambush-small-btn red-text btn-import-to-wl" data-source="screen" data-idx="' + idx + '">+埋伏池</a>' +
                '<a class="btn-flat ambush-small-btn teal-text btn-send-to-calc" data-source="screen" data-idx="' + idx + '">343算仓</a>' +
                "</td>" +
                "</tr>"
            );
          });
        }
        $("#ambush_screen_result_wrap").removeClass("hide");
      },
      error: function () {
        $btn.removeClass("disabled");
        closeLoading();
        showErr("批量扫描请求失败，请检查网络连接或稍后重试");
      },
    });
  });

  $(document).on("click", ".btn-screen-detail", function () {
    var idx = Number($(this).data("idx"));
    var r = lastScreenReports[idx];
    if (!r) return;
    $("#ambush_detail_modal_body").html(renderReportCard(r, idx, "screen"));
    $("#ambush_detail_modal_body .ambush-table-wrap").removeClass("hide");
    var inst = M.Modal.getInstance($("#ambush_detail_modal")[0]) || M.Modal.init($("#ambush_detail_modal")[0]);
    inst.open();
  });

  $("#screen_export_csv").click(function () {
    if (typeof tableExport === "function") {
      tableExport("ambush_screen_table", "investool-ambush-screen", "csv");
    }
  });

  // 联动操作：从诊断/筛选结果加入埋伏池 或 带入 3-4-3 计算器
  function getReportBySource(source, idx) {
    if (source === "diag") return lastDiagnoseReports[idx];
    if (source === "screen") return lastScreenReports[idx];
    return null;
  }

  $(document).on("click", ".btn-import-to-wl", function () {
    var r = getReportBySource($(this).data("source"), Number($(this).data("idx")));
    if (!r) return;
    openWatchlistModal({
      code: r.code || r.pure_code,
      name: r.name,
      industry: r.industry || "其他",
      pool:
        r.pool_type && r.pool_type.indexOf("C池") !== -1
          ? "C池·底部放量"
          : r.pool_type && r.pool_type.indexOf("B池") !== -1
          ? "B池·事件/高低切"
          : "A池·景气反转",
      stage: "观察哨",
      position: 15,
      catalyst: r.fina_appoint_publish_date && r.fina_appoint_publish_date !== "--" ? "财报窗口(" + r.fina_appoint_publish_date + ")" : "",
      catalystDate: r.fina_appoint_publish_date && /^\d{4}-\d{2}-\d{2}$/.test(r.fina_appoint_publish_date) ? r.fina_appoint_publish_date : addDaysStr(30),
      entryDate: "",
      buyZone: r.box_low > 0 ? fmtNum(r.box_low, 2) + "~" + fmtNum(r.price, 2) : fmtNum(r.price, 2),
      price: r.price,
      stopLoss: r.suggested_stop_loss,
      target1: r.suggested_target_1,
      thesis: r.summary || "",
    });
  });

  $(document).on("click", ".btn-send-to-calc", function () {
    var r = getReportBySource($(this).data("source"), Number($(this).data("idx")));
    if (!r) return;
    fillCalculator({
      name: r.name + " (" + (r.pure_code || r.code) + ")",
      price: r.price,
      stopLoss: r.suggested_stop_loss,
      breakout: r.suggested_breakout,
      target1: r.suggested_target_1,
      tradeType: r.pool_type && r.pool_type.indexOf("B池") !== -1 ? "event" : "reversal",
    });
    switchMainTab("tab_calculator");
    var detailInst = M.Modal.getInstance($("#ambush_detail_modal")[0]);
    if (detailInst) detailInst.close();
  });

  // ==================== 四、埋伏池 & 催化日历 ====================
  function renderWatchlist() {
    var r = REGIMES[currentRegimeKey];
    var totalPos = 0;
    var activeCount = 0;
    var upcomingCatalysts = 0;
    var timeStopAlerts = 0;
    var industryPos = {};
    var riskAlerts = [];

    watchlist.forEach(function (item) {
      var pos = Number(item.position || 0);
      var isHolding = item.stage !== "观察哨";
      if (isHolding) {
        activeCount++;
        totalPos += pos;
        var ind = item.industry || "未分类";
        industryPos[ind] = (industryPos[ind] || 0) + pos;
        if (pos > 25) {
          riskAlerts.push("单票超限：「" + item.name + "」计划仓位 " + pos + "% > 25% 上限");
        }
        var holdDays = estimateTradingDaysSince(item.entryDate);
        if (holdDays >= 20) {
          timeStopAlerts++;
          riskAlerts.push("时间止损预警：「" + item.name + "」已持仓约 " + holdDays + " 个交易日，请核查是否滞涨换股");
        }
      }
      var daysLeft = diffCalendarDays(item.catalystDate);
      if (daysLeft !== null && daysLeft >= 0 && daysLeft <= 30) {
        upcomingCatalysts++;
      }
    });

    Object.keys(industryPos).forEach(function (ind) {
      if (industryPos[ind] > 30) {
        riskAlerts.push("行业集中度超限：「" + ind + "」合计仓位 " + industryPos[ind].toFixed(0) + "% > 30% 上限");
      }
    });
    if (totalPos > r.maxTotal) {
      riskAlerts.push("总仓位超限：当前持仓规划 " + totalPos.toFixed(0) + "% 超过「" + r.name + "」上限 " + r.maxTotal + "%");
    }
    if (activeCount > 5) {
      riskAlerts.push("持股偏分散：当前已建仓 " + activeCount + " 只，建议聚焦 3~5 只高确定性标的");
    }

    $("#wl_kpi_count").text(watchlist.length + "（已建仓 " + activeCount + "）");
    $("#wl_kpi_position").text(totalPos.toFixed(0) + "%");
    $("#wl_kpi_position_sub").text("当前环境上限：" + r.maxTotal + "%");
    $("#wl_kpi_catalysts").text(upcomingCatalysts);
    $("#wl_kpi_timestop").text(timeStopAlerts);

    // 行业分布条
    var $indBars = $("#wl_industry_bars");
    $indBars.empty();
    var inds = Object.keys(industryPos);
    if (inds.length === 0) {
      $indBars.html('<span class="grey-text" style="font-size:0.86rem;">暂无已建仓标的，添加并切换到「底仓30%」以上阶段后将自动统计行业分散度。</span>');
    } else {
      var barHtml = '<div class="ambush-inline-actions">';
      inds.sort(function (a, b) {
        return industryPos[b] - industryPos[a];
      });
      inds.forEach(function (ind) {
        var v = industryPos[ind];
        var cls = v > 30 ? "danger" : "ok";
        barHtml += '<span class="pill-tag ' + cls + '">' + escHtml(ind) + "：" + v.toFixed(0) + "%</span>";
      });
      barHtml += "</div>";
      $indBars.html(barHtml);
    }

    var $alerts = $("#wl_risk_alerts");
    $alerts.empty();
    if (riskAlerts.length > 0) {
      $alerts.html('<div class="veto-banner" style="margin-bottom:0;"><strong>风控纪律提醒：</strong><br/>' + riskAlerts.map(escHtml).join("<br/>") + "</div>");
    } else if (watchlist.length > 0) {
      $alerts.html('<span class="pill-tag ok">全部仓位、行业集中度与持仓周期符合纪律红线</span>');
    }

    // 催化日历时间轴
    var $timeline = $("#wl_catalyst_timeline");
    $timeline.empty();
    var withCatalyst = watchlist
      .filter(function (it) {
        return it.catalystDate;
      })
      .slice()
      .sort(function (a, b) {
        return a.catalystDate.localeCompare(b.catalystDate);
      });

    if (withCatalyst.length === 0) {
      $timeline.html('<div class="grey-text" style="font-size:0.88rem;">暂无催化日程。点击上方「新增埋伏标的」或「载入精选标的池」即可生成未来 30~60 天催化日历。</div>');
    } else {
      withCatalyst.forEach(function (it) {
        var dLeft = diffCalendarDays(it.catalystDate);
        var cls = "";
        var countdownTag = "";
        if (dLeft < 0) {
          cls = "overdue";
          countdownTag = '<span class="pill-tag">已过 ' + Math.abs(dLeft) + " 天（复核兑现情况）</span>";
        } else if (dLeft <= 7) {
          cls = "soon";
          countdownTag = '<span class="pill-tag danger">倒计时 ' + dLeft + " 天 · 临近兑现窗口</span>";
        } else if (dLeft <= 30) {
          cls = "soon";
          countdownTag = '<span class="pill-tag warn">倒计时 ' + dLeft + " 天</span>";
        } else {
          countdownTag = '<span class="pill-tag">倒计时 ' + dLeft + " 天</span>";
        }
        $timeline.append(
          '<div class="catalyst-item ' + cls + '">' +
            "<div>" +
            "<strong>" + escHtml(it.catalystDate) + "</strong> · " +
            "<strong>" + escHtml(it.name) + " (" + escHtml(it.code) + ")</strong> " +
            poolTagHtml(it.pool || "") +
            '<div class="grey-text text-darken-2" style="font-size:0.86rem;margin-top:2px;">催化事件：' + escHtml(it.catalyst || "未填写") + "</div>" +
            "</div>" +
            "<div>" + countdownTag + '<span class="pill-tag">' + escHtml(it.stage) + "</span></div>" +
            "</div>"
        );
      });
    }

    // 埋伏池表格
    var $tbody = $("#wl_table tbody");
    $tbody.empty();
    if (watchlist.length === 0) {
      $tbody.html('<tr><td colspan="9" class="grey-text">埋伏池为空，可从「今日每日策略 / 个股诊断 / 批量选股」一键加入，或点击「载入精选标的池」导入真实 A 股候选标的。</td></tr>');
    } else {
      watchlist.forEach(function (it) {
        var holdDays = it.stage !== "观察哨" ? estimateTradingDaysSince(it.entryDate) : 0;
        var holdTag =
          it.stage === "观察哨"
            ? '<span class="pill-tag">观察哨</span>'
            : holdDays >= 20
            ? '<span class="pill-tag danger">' + escHtml(it.stage) + " · " + holdDays + "交易日(预警)</span>"
            : '<span class="pill-tag ok">' + escHtml(it.stage) + (holdDays > 0 ? " · " + holdDays + "日" : "") + "</span>";
        $tbody.append(
          "<tr>" +
            '<td><span class="stock-code-chip">' + escHtml(it.code) + "</span></td>" +
            "<td><strong>" + escHtml(it.name) + "</strong></td>" +
            "<td>" + poolTagHtml(it.pool || "") + "<br/><span class='grey-text'>" + escHtml(it.industry || "--") + "</span></td>" +
            '<td style="white-space:normal;max-width:220px;text-align:left;">' + escHtml(it.thesis || "--") + "</td>" +
            "<td>" + escHtml(it.catalyst || "--") + "<br/><span class='grey-text'>" + escHtml(it.catalystDate || "--") + "</span></td>" +
            "<td>买区:" + escHtml(it.buyZone || "--") + "<br/>止损:" + fmtNum(it.stopLoss, 2) + " / 目标:" + fmtNum(it.target1, 2) + "</td>" +
            "<td><strong>" + Number(it.position || 0) + "%</strong></td>" +
            "<td>" + holdTag + "</td>" +
            "<td>" +
            '<a class="btn-flat ambush-small-btn teal-text wl-calc-btn" data-id="' + escHtml(it.id) + '">343</a>' +
            '<a class="btn-flat ambush-small-btn blue-text wl-edit-btn" data-id="' + escHtml(it.id) + '">编辑</a>' +
            '<a class="btn-flat ambush-small-btn orange-text wl-close-btn" data-id="' + escHtml(it.id) + '">转复盘</a>' +
            '<a class="btn-flat ambush-small-btn red-text wl-del-btn" data-id="' + escHtml(it.id) + '">删</a>' +
            "</td>" +
            "</tr>"
        );
      });
    }

    renderRegimeBar();
  }

  function openWatchlistModal(prefill) {
    var p = prefill || {};
    $("#wl_edit_id").val(p.id || "");
    $("#wl_modal_title").text(p.id ? "编辑埋伏标的" : "新增埋伏标的");
    $("#wl_f_code").val(p.code || "");
    $("#wl_f_name").val(p.name || "");
    $("#wl_f_industry").val(p.industry || "");
    $("#wl_f_pool").val(p.pool || "A池·景气反转");
    $("#wl_f_stage").val(p.stage || "观察哨");
    $("#wl_f_position").val(p.position !== undefined ? p.position : 15);
    $("#wl_f_catalyst").val(p.catalyst || "");
    $("#wl_f_catalyst_date").val(p.catalystDate || addDaysStr(30));
    $("#wl_f_entry_date").val(p.entryDate || "");
    $("#wl_f_buy_zone").val(p.buyZone || "");
    $("#wl_f_price").val(p.price || "");
    $("#wl_f_stop").val(p.stopLoss || "");
    $("#wl_f_target").val(p.target1 || "");
    $("#wl_f_thesis").val(p.thesis || "");

    M.FormSelect.init(document.querySelectorAll("#wl_edit_modal select"));
    M.updateTextFields();
    var inst = M.Modal.getInstance($("#wl_edit_modal")[0]) || M.Modal.init($("#wl_edit_modal")[0]);
    inst.open();
  }

  $("#wl_add_btn").click(function () {
    openWatchlistModal();
  });

  $("#wl_save_btn").click(function () {
    var code = $.trim($("#wl_f_code").val());
    var name = $.trim($("#wl_f_name").val());
    if (!code || !name) {
      M.toast({ html: "请填写股票代码和名称" });
      return;
    }
    var id = $("#wl_edit_id").val() || "wl_" + Date.now();
    var stage = $("#wl_f_stage").val();
    var entryDate = $("#wl_f_entry_date").val();
    if (stage !== "观察哨" && !entryDate) {
      entryDate = todayStr();
    }
    var record = {
      id: id,
      code: code,
      name: name,
      industry: $.trim($("#wl_f_industry").val()) || "其他",
      pool: $("#wl_f_pool").val(),
      stage: stage,
      position: Number($("#wl_f_position").val() || 0),
      catalyst: $.trim($("#wl_f_catalyst").val()),
      catalystDate: $("#wl_f_catalyst_date").val(),
      entryDate: entryDate,
      buyZone: $.trim($("#wl_f_buy_zone").val()),
      price: Number($("#wl_f_price").val() || 0),
      stopLoss: Number($("#wl_f_stop").val() || 0),
      target1: Number($("#wl_f_target").val() || 0),
      thesis: $.trim($("#wl_f_thesis").val()),
    };

    var existIdx = watchlist.findIndex(function (x) {
      return x.id === id;
    });
    if (existIdx >= 0) {
      watchlist[existIdx] = record;
    } else {
      watchlist.unshift(record);
    }
    saveJson(STORAGE_KEYS.watchlist, watchlist);
    renderWatchlist();
    M.Modal.getInstance($("#wl_edit_modal")[0]).close();
    M.toast({ html: "已保存至我的埋伏池" });
  });

  $(document).on("click", ".wl-edit-btn", function () {
    var id = $(this).data("id");
    var item = watchlist.find(function (x) { return x.id === id; });
    if (item) openWatchlistModal(item);
  });

  $(document).on("click", ".wl-del-btn", function () {
    var id = $(this).data("id");
    watchlist = watchlist.filter(function (x) { return x.id !== id; });
    saveJson(STORAGE_KEYS.watchlist, watchlist);
    renderWatchlist();
    M.toast({ html: "已移除该埋伏标的" });
  });

  $(document).on("click", ".wl-calc-btn", function () {
    var id = $(this).data("id");
    var item = watchlist.find(function (x) { return x.id === id; });
    if (!item) return;
    fillCalculator({
      name: item.name + " (" + item.code + ")",
      price: item.price || 10,
      stopLoss: item.stopLoss || (item.price ? item.price * 0.92 : 9.2),
      breakout: item.price ? item.price * 1.06 : 10.6,
      target1: item.target1 || (item.price ? item.price * 1.2 : 12),
      targetPct: item.position || 20,
      tradeType: item.pool && item.pool.indexOf("B池") !== -1 ? "event" : "reversal",
    });
    switchMainTab("tab_calculator");
  });

  $(document).on("click", ".wl-close-btn", function () {
    var id = $(this).data("id");
    var item = watchlist.find(function (x) { return x.id === id; });
    if (!item) return;
    $("#jr_f_date").val(todayStr());
    $("#jr_f_name").val(item.name + " (" + item.code + ")");
    $("#jr_f_pool").val(item.pool || "A池·景气反转");
    $("#jr_f_buy").val(item.price || "");
    $("#jr_f_sell").val(item.target1 || item.price || "");
    $("#jr_f_days").val(Math.max(1, estimateTradingDaysSince(item.entryDate) || 12));
    $("#jr_f_note").val(item.catalyst ? "催化：" + item.catalyst : "");
    M.FormSelect.init(document.querySelectorAll("#jr_add_modal select"));
    M.updateTextFields();
    var inst = M.Modal.getInstance($("#jr_add_modal")[0]) || M.Modal.init($("#jr_add_modal")[0]);
    inst.open();
  });

  $("#wl_load_demo_btn").click(function () {
    watchlist = buildCuratedWatchlist();
    saveJson(STORAGE_KEYS.watchlist, watchlist);
    renderWatchlist();
    M.toast({ html: "已载入 8 只 A 股精选埋伏标的与催化日历" });
  });

  $("#wl_export_json_btn").click(function () {
    downloadJson("investool-ambush-watchlist.json", watchlist);
  });

  $("#wl_import_json_btn").click(function () {
    $("#wl_import_file").click();
  });

  $("#wl_import_file").change(function (e) {
    var file = e.target.files[0];
    if (!file) return;
    var reader = new FileReader();
    reader.onload = function (ev) {
      try {
        var parsed = JSON.parse(ev.target.result);
        if (!Array.isArray(parsed)) throw new Error("格式不正确");
        watchlist = parsed;
        saveJson(STORAGE_KEYS.watchlist, watchlist);
        renderWatchlist();
        M.toast({ html: "成功导入 " + parsed.length + " 条埋伏池记录" });
      } catch (err) {
        showErr("导入失败：JSON 文件格式无效");
      }
    };
    reader.readAsText(file);
    $(this).val("");
  });

  function downloadJson(filename, data) {
    var blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
    var url = URL.createObjectURL(blob);
    var a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  }

  // ==================== 五、3-4-3 仓位与三维风控计算器 ====================
  function fillCalculator(cfg) {
    if (cfg.name) $("#calc_stock_name").val(cfg.name);
    if (cfg.price > 0) $("#calc_current_price").val(fmtNum(cfg.price, 2));
    if (cfg.stopLoss > 0) $("#calc_stop_loss").val(fmtNum(cfg.stopLoss, 2));
    if (cfg.breakout > 0) $("#calc_breakout").val(fmtNum(cfg.breakout, 2));
    if (cfg.target1 > 0) $("#calc_target1").val(fmtNum(cfg.target1, 2));
    if (cfg.targetPct > 0) $("#calc_target_pct").val(cfg.targetPct);
    if (cfg.tradeType) {
      $("#calc_trade_type").val(cfg.tradeType);
      M.FormSelect.init(document.querySelectorAll("#tab_calculator select"));
    }
    M.updateTextFields();
    runPositionCalculator();
  }

  function roundToLot(shares) {
    if (shares < 100) return 0;
    return Math.floor(shares / 100) * 100;
  }

  function runPositionCalculator() {
    var capital = Number($("#calc_total_capital").val() || 0);
    var targetPct = Number($("#calc_target_pct").val() || 0);
    var maxRiskPct = Number($("#calc_max_risk_pct").val() || 1.5);
    var price = Number($("#calc_current_price").val() || 0);
    var stopLoss = Number($("#calc_stop_loss").val() || 0);
    var breakout = Number($("#calc_breakout").val() || 0);
    var target1 = Number($("#calc_target1").val() || 0);
    var tradeType = $("#calc_trade_type").val() || "reversal";

    if (capital > 0) saveJson(STORAGE_KEYS.capital, capital);

    var regime = REGIMES[currentRegimeKey];
    var banners = [];

    if (capital <= 0 || price <= 0 || stopLoss <= 0 || stopLoss >= price) {
      $("#calc_risk_banners").html('<div class="veto-banner">请确保总资金 > 0、现价 > 0 且结构止损位严格低于现价。</div>');
      return;
    }

    var stopLossPct = ((price - stopLoss) / price) * 100;
    var target1Pct = target1 > price ? ((target1 - price) / price) * 100 : 0;
    var rr = stopLossPct > 0 ? target1Pct / stopLossPct : 0;

    // 计划金额 vs 大盘单票上限 vs 以损定仓上限
    var plannedBudget = capital * (targetPct / 100);
    var maxRiskMoney = capital * (maxRiskPct / 100);
    var riskCappedBudget = maxRiskMoney / (stopLossPct / 100);
    var regimeCapBudget = capital * (regime.maxSingle / 100);

    var effectiveBudget = Math.min(plannedBudget, riskCappedBudget, regimeCapBudget);

    if (targetPct > regime.maxSingle) {
      banners.push(
        "当前大盘处于「" + regime.name + "」，建议单票上限 ≤ " + regime.maxSingle + "%，系统已按 " + regime.maxSingle + "% 约束最大仓位。"
      );
    }
    if (plannedBudget > riskCappedBudget) {
      var riskCapPct = (riskCappedBudget / capital) * 100;
      banners.push(
        "以损定仓触发：止损空间达 -" +
          stopLossPct.toFixed(2) +
          "%，为守住单笔最大亏损 ≤ 总资金 " +
          maxRiskPct +
          "%（" +
          maxRiskMoney.toFixed(0) +
          "元），建议单票仓位压缩至 " +
          riskCapPct.toFixed(1) +
          "%（" +
          riskCappedBudget.toFixed(0) +
          "元）。"
      );
    }
    if (rr < 2.0) {
      banners.push("盈亏比偏低（" + rr.toFixed(2) + ":1 < 2:1），建议等待缩量回踩更靠近箱体下沿再介入，拉高赔率。");
    }

    var $banners = $("#calc_risk_banners");
    if (banners.length > 0) {
      $banners.html('<div class="veto-banner">' + banners.map(escHtml).join("<br/>") + "</div>");
    } else {
      $banners.html(
        '<div style="background:#e8f5e9;color:#2e7d32;border:1px solid #c8e6c9;border-radius:6px;padding:8px 12px;margin-bottom:12px;font-size:0.88rem;">' +
          "风控体检全部通过：赔率（" + rr.toFixed(2) + ":1）与风险敞口（≤ " + maxRiskPct + "% 总资金）均符合低位埋伏纪律。" +
          "</div>"
      );
    }

    var effectivePct = (effectiveBudget / capital) * 100;
    var dipPrice = Number((price * 0.92).toFixed(2));
    if (dipPrice <= stopLoss) dipPrice = Number(((price + stopLoss) / 2).toFixed(2));
    var t2Price = breakout > price ? breakout : Number((price * 1.05).toFixed(2));
    var t3Price = Number((t2Price * 1.02).toFixed(2));

    var s1 = roundToLot((effectiveBudget * 0.3) / price);
    var s2 = roundToLot((effectiveBudget * 0.4) / t2Price);
    var s3 = roundToLot((effectiveBudget * 0.3) / t3Price);
    var totalShares = s1 + s2 + s3;
    var m1 = s1 * price;
    var m2 = s2 * t2Price;
    var m3 = s3 * t3Price;
    var totalCost = m1 + m2 + m3;
    var avgCost = totalShares > 0 ? totalCost / totalShares : price;
    var actualLoss = totalShares > 0 ? Math.max(0, (avgCost - stopLoss) * totalShares) : 0;
    var actualLossPct = (actualLoss / capital) * 100;

    $("#calc_summary_metrics").html(
      '<div class="metric-cell"><div class="metric-label">风控后可执行预算</div><div class="metric-val">' +
        effectiveBudget.toFixed(0) + "元 (" + effectivePct.toFixed(1) + "%)</div></div>" +
      '<div class="metric-cell"><div class="metric-label">止损空间 / 潜在盈亏比</div><div class="metric-val ' +
        (rr >= 2 ? "text-up" : "text-warn") + '">-' + stopLossPct.toFixed(1) + "% / " + rr.toFixed(2) + ":1</div></div>" +
      '<div class="metric-cell"><div class="metric-label">3-4-3 满额总股数 / 均价</div><div class="metric-val">' +
        totalShares + "股 / " + avgCost.toFixed(2) + "元</div></div>" +
      '<div class="metric-cell"><div class="metric-label">触发结构止损最大亏额</div><div class="metric-val text-down">-' +
        actualLoss.toFixed(0) + "元 (-" + actualLossPct.toFixed(2) + "%)</div></div>"
    );

    $("#calc_tranche_table tbody").html(
      "<tr>" +
        "<td><strong>第1笔 · 底仓试探</strong></td><td>30%</td>" +
        '<td style="white-space:normal;text-align:left;">缩量回踩箱体下沿/MA20企稳时介入，建立观察哨</td>' +
        "<td>" + price.toFixed(2) + "</td><td><strong>" + s1 + "</strong></td><td>" + m1.toFixed(0) + "</td>" +
      "</tr>" +
      "<tr>" +
        "<td><strong>第2笔 · 确认加仓</strong></td><td>40%</td>" +
        '<td style="white-space:normal;text-align:left;">【优先】放量突破箱体上沿加仓；【受限备选】大盘错杀缩量至 ' + dipPrice.toFixed(2) + " 企稳补仓（破位严禁补）</td>" +
        "<td>" + t2Price.toFixed(2) + "</td><td><strong>" + s2 + "</strong></td><td>" + m2.toFixed(0) + "</td>" +
      "</tr>" +
      "<tr>" +
        "<td><strong>第3笔 · 机动/主升</strong></td><td>30%</td>" +
        '<td style="white-space:normal;text-align:left;">磨底期依托箱体做T降本；若直接放量启动则首次缩量回踩5/10日线加仓</td>' +
        "<td>" + t3Price.toFixed(2) + "</td><td><strong>" + s3 + "</strong></td><td>" + m3.toFixed(0) + "</td>" +
      "</tr>"
    );

    // 减仓 1/3 后剩余持仓成本测算
    var sellThirdShares = roundToLot(totalShares / 3);
    var remainShares = totalShares - sellThirdShares;
    var remainCost =
      remainShares > 0 && target1 > 0
        ? (totalCost - sellThirdShares * target1) / remainShares
        : avgCost;

    var exitHtml =
      "<strong>1. 三道止损铁律：</strong><br/>" +
      "• <strong>结构止损</strong>：收盘有效跌破 <strong>" + stopLoss.toFixed(2) + " 元</strong>（跌破箱体下沿且2~3日无法收回，或放量破位大阴线）无条件离场。<br/>" +
      "• <strong>逻辑止损</strong>：业绩预告低于预期、核心催化证伪、突发大额减持，无论盈亏直接清仓。<br/>" +
      "• <strong>时间止损</strong>：底仓建仓后超 <strong>20~30 个交易日</strong>或催化窗口兑现但毫无量价反应，果断换股。<br/><br/>" +
      "<strong>2. 动态止盈方案（当前选择：" + (tradeType === "event" ? "事件/轮动型" : "景气反转/波段型") + "）：</strong><br/>";

    if (tradeType === "event") {
      exitHtml +=
        "• 买在分歧、卖在一致：催化正式落地、板块高潮爆量上影或乖离5日线 >12% 时，先止盈 <strong>50%~70%</strong>，剩余仓位守 <strong>5日均线</strong> 止盈。<br/>" +
        "• 第一目标参考位 <strong>" + target1.toFixed(2) + " 元</strong>（+" + target1Pct.toFixed(1) + "%）。";
    } else {
      exitHtml +=
        "• 触及第一目标位 <strong>" + target1.toFixed(2) + " 元</strong>（+" + target1Pct.toFixed(1) + "%）先减仓 1/3（约 " + sellThirdShares + " 股），剩余 " + remainShares + " 股持仓成本摊薄至约 <strong>" + remainCost.toFixed(2) + " 元</strong>。<br/>" +
        "• 主升持有段切换为趋势追踪：不有效跌破 <strong>10日/20日均线</strong> 继续持有，同时设定<strong>自浮盈最高点回撤 6%~8%</strong> 保护清仓线。";
    }
    $("#calc_exit_plan").html(exitHtml);
  }

  $("#calc_run_btn").click(runPositionCalculator);
  $("#tab_calculator input, #tab_calculator select").on("change keyup", runPositionCalculator);

  // ==================== 六、开仓 SOP 清单 & 月度复盘统计 ====================
  function renderSopChecklist() {
    var $box = $("#sop_checklist_container");
    $box.empty();
    var total = 0;
    var checked = 0;

    SOP_ITEMS.forEach(function (grp) {
      var html = '<div class="sop-group"><div class="sop-group-title">' + escHtml(grp.group) + "</div>";
      grp.items.forEach(function (item) {
        total++;
        var isChecked = !!sopState[item.id];
        if (isChecked) checked++;
        html +=
          '<label class="sop-item">' +
          '<input type="checkbox" class="filled-in sop-check-input" data-id="' + item.id + '" ' + (isChecked ? 'checked="checked"' : "") + ">" +
          '<span style="color:#263238;font-size:0.86rem;">' + escHtml(item.text) + "</span>" +
          "</label>";
      });
      html += "</div>";
      $box.append(html);
    });

    var pct = total > 0 ? Math.round((checked / total) * 100) : 0;
    var bannerHtml = "";
    if (checked === total) {
      bannerHtml = '<span class="pill-tag ok">检查完成 ' + checked + "/" + total + "（100%）· 符合低位埋伏开仓纪律</span>";
    } else if (pct >= 75) {
      bannerHtml = '<span class="pill-tag warn">已完成 ' + checked + "/" + total + "（" + pct + "%）· 建议补齐剩余关键确认项</span>";
    } else {
      bannerHtml = '<span class="pill-tag danger">仅完成 ' + checked + "/" + total + "（" + pct + "%）· 严禁冲动开仓</span>";
    }
    $("#sop_readiness_banner").html(bannerHtml);
  }

  $(document).on("change", ".sop-check-input", function () {
    var id = $(this).data("id");
    sopState[id] = $(this).is(":checked");
    saveJson(STORAGE_KEYS.sop, sopState);
    renderSopChecklist();
  });

  $("#sop_reset_btn").click(function () {
    sopState = {};
    saveJson(STORAGE_KEYS.sop, sopState);
    renderSopChecklist();
    M.toast({ html: "SOP 检查清单已重置" });
  });

  function renderJournal() {
    var count = journal.length;
    var wins = 0;
    var winPctSum = 0;
    var lossCount = 0;
    var lossPctSum = 0;
    var daysSum = 0;
    var stopStructure = 0;
    var stopLogic = 0;
    var stopTime = 0;

    journal.forEach(function (t) {
      var pnl = t.buy > 0 ? ((t.sell - t.buy) / t.buy) * 100 : 0;
      daysSum += Number(t.days || 0);
      if (pnl > 0) {
        wins++;
        winPctSum += pnl;
      } else {
        lossCount++;
        lossPctSum += Math.abs(pnl);
      }
      if (t.exitType === "结构止损") stopStructure++;
      else if (t.exitType === "逻辑止损") stopLogic++;
      else if (t.exitType === "时间止损") stopTime++;
    });

    var totalStops = stopStructure + stopLogic + stopTime;
    var winRate = count > 0 ? (wins / count) * 100 : 0;
    var avgWin = wins > 0 ? winPctSum / wins : 0;
    var avgLoss = lossCount > 0 ? lossPctSum / lossCount : 0;
    var payoff = avgLoss > 0 ? avgWin / avgLoss : avgWin > 0 ? avgWin : 0;
    var avgDays = count > 0 ? daysSum / count : 0;
    var timeStopRatio = totalStops > 0 ? (stopTime / totalStops) * 100 : 0;

    $("#jr_kpi_winrate").text(count > 0 ? winRate.toFixed(1) + "%" : "--");
    $("#jr_kpi_trades").text("共 " + count + " 笔（胜 " + wins + " / 负 " + lossCount + "）");
    $("#jr_kpi_rr").text(count > 0 ? payoff.toFixed(2) + ":1" : "--");
    $("#jr_kpi_days").text(count > 0 ? avgDays.toFixed(1) + " 日" : "--");
    $("#jr_kpi_timestop_ratio").text(totalStops > 0 ? timeStopRatio.toFixed(0) + "%" : "--");
    $("#jr_kpi_stop_detail").text("结构" + stopStructure + " / 逻辑" + stopLogic + " / 时间" + stopTime);

    var advices = [];
    if (count === 0) {
      advices.push("暂无已完结交易记录。坚持每月底统计「胜率、盈亏比、平均持仓天数、各类止损占比」，才能持续迭代埋伏系统。");
    } else {
      if (totalStops > 0 && timeStopRatio >= 35) {
        advices.push("【时间止损偏高】占比达 " + timeStopRatio.toFixed(0) + "%，说明催化筛选过弱或左侧入场过早，建议严格坚持无30~60天催化不建仓。");
      }
      if (totalStops > 0 && (stopStructure / totalStops) * 100 >= 40) {
        advices.push("【结构止损偏高】建议加强大盘环境滤网，并尽量等待站稳 MA20 或缩量企稳后再下底仓，减少接飞刀。");
      }
      if (payoff > 0 && payoff < 1.5) {
        advices.push("【盈亏比偏低】当前平均盈亏比 " + payoff.toFixed(2) + ":1，检查是否启动初期过早卖飞主升，建议用 10日/20日线追踪剩余仓位。");
      }
      if (advices.length === 0) {
        advices.push("当前交易系统指标健康（胜率 " + winRate.toFixed(1) + "%，平均盈亏比 " + payoff.toFixed(2) + ":1，平均持仓 " + avgDays.toFixed(1) + " 交易日），请继续严守仓位与止损纪律。");
      }
    }
    $("#jr_auto_diagnosis").html("<strong>系统自动复盘诊断：</strong><br/>" + advices.map(escHtml).join("<br/>"));

    var $tbody = $("#jr_table tbody");
    $tbody.empty();
    if (count === 0) {
      $tbody.html('<tr><td colspan="9" class="grey-text">尚无已完结实盘记录，点击右上角「记录已完结交易」或在埋伏池点击「转复盘」录入。</td></tr>');
    } else {
      journal.forEach(function (t) {
        var pnl = t.buy > 0 ? ((t.sell - t.buy) / t.buy) * 100 : 0;
        var pnlCls = pnl >= 0 ? "text-up" : "text-down";
        $tbody.append(
          "<tr>" +
            "<td>" + escHtml(t.date) + "</td>" +
            "<td><strong>" + escHtml(t.name) + "</strong></td>" +
            "<td>" + poolTagHtml(t.pool || "") + "</td>" +
            "<td>" + fmtNum(t.buy, 2) + " → " + fmtNum(t.sell, 2) + "</td>" +
            '<td class="' + pnlCls + '"><strong>' + (pnl >= 0 ? "+" : "") + pnl.toFixed(2) + "%</strong></td>" +
            "<td>" + Number(t.days || 0) + " 日</td>" +
            "<td><span class='pill-tag'>" + escHtml(t.exitType) + "</span></td>" +
            '<td style="white-space:normal;max-width:200px;text-align:left;">' + escHtml(t.note || "--") + "</td>" +
            '<td><a class="btn-flat ambush-small-btn red-text jr-del-btn" data-id="' + escHtml(t.id) + '">删</a></td>' +
          "</tr>"
        );
      });
    }
  }

  $("#journal_add_btn").click(function () {
    $("#jr_f_date").val(todayStr());
    $("#jr_f_name").val("");
    $("#jr_f_buy").val("");
    $("#jr_f_sell").val("");
    $("#jr_f_days").val(15);
    $("#jr_f_note").val("");
    M.FormSelect.init(document.querySelectorAll("#jr_add_modal select"));
    M.updateTextFields();
    var inst = M.Modal.getInstance($("#jr_add_modal")[0]) || M.Modal.init($("#jr_add_modal")[0]);
    inst.open();
  });

  $("#jr_save_btn").click(function () {
    var name = $.trim($("#jr_f_name").val());
    var buy = Number($("#jr_f_buy").val() || 0);
    var sell = Number($("#jr_f_sell").val() || 0);
    if (!name || buy <= 0 || sell <= 0) {
      M.toast({ html: "请填写完整标的及买卖均价" });
      return;
    }
    journal.unshift({
      id: "jr_" + Date.now(),
      date: $("#jr_f_date").val() || todayStr(),
      name: name,
      pool: $("#jr_f_pool").val(),
      buy: buy,
      sell: sell,
      days: Number($("#jr_f_days").val() || 1),
      exitType: $("#jr_f_exit").val(),
      note: $.trim($("#jr_f_note").val()),
    });
    saveJson(STORAGE_KEYS.journal, journal);
    renderJournal();
    M.Modal.getInstance($("#jr_add_modal")[0]).close();
    M.toast({ html: "已保存复盘记录" });
  });

  $(document).on("click", ".jr-del-btn", function () {
    var id = $(this).data("id");
    journal = journal.filter(function (x) { return x.id !== id; });
    saveJson(STORAGE_KEYS.journal, journal);
    renderJournal();
  });

  $("#journal_export_btn").click(function () {
    downloadJson("investool-ambush-journal.json", journal);
  });

  // ==================== 七、今日每日策略（自动定时更新 + 历史回溯） ====================
  var currentDailySnapshot = null;
  var dailyHistoryViewing = false;
  var selectedDailyPool = "ALL";

  function renderDailyConfig(cfg) {
    if (!cfg) return;
    $("#daily_cfg_enabled").prop("checked", !!cfg.auto_update_enabled);
    $("#daily_cfg_startup").prop("checked", !!cfg.update_on_startup_if_stale);
    $("#daily_cfg_scan").prop("checked", !!cfg.include_market_scan);
    if (Array.isArray(cfg.update_times) && cfg.update_times.length > 0) {
      $("#daily_cfg_times").val(cfg.update_times.join(","));
    }
    if (Array.isArray(cfg.tracked_codes) && cfg.tracked_codes.length > 0) {
      $("#daily_cfg_codes").val(cfg.tracked_codes.join(","));
    }
    M.updateTextFields();
  }

  function renderDailyHistoryOptions(dates, selectedDate) {
    var $sel = $("#daily_history_select");
    if ($sel.length === 0) return;
    $sel.empty();
    $sel.append('<option value="">今日最新策略</option>');
    if (Array.isArray(dates)) {
      dates.forEach(function (d) {
        $sel.append('<option value="' + escHtml(d) + '">' + escHtml(d) + " 历史归档</option>");
      });
    }
    if (selectedDate) {
      $sel.val(selectedDate);
    }
  }

  function renderDailySnapshot(snap, nextRun) {
    if (!snap) return;
    currentDailySnapshot = snap;
    var items = Array.isArray(snap.items) ? snap.items : [];

    $("#daily_kpi_date").text(snap.strategy_date || "--");
    $("#daily_kpi_updated").text("更新时间：" + (snap.updated_at || "--"));
    $("#daily_kpi_count").text(items.length + " 只");
    $("#daily_kpi_live").text(
      snap.live_success_count > 0
        ? "其中 " + snap.live_success_count + " 只已按最新实时行情重算"
        : "已加载精选实盘标的（联网自动实时重算）"
    );
    $("#daily_kpi_regime").text(snap.regime_label || snap.market_regime || "--");
    $("#daily_kpi_pos").text("建议总仓位上限 " + (snap.recommended_total_pos || 0) + "%");
    if (nextRun) {
      $("#daily_kpi_nextrun").text(nextRun);
    }

    var badgeText = "本地基准快照";
    var badgeCls = "pill-tag warn";
    if (snap.source === "live_realtime") {
      badgeText = "实时行情重算";
      badgeCls = "pill-tag ok";
    } else if (snap.source === "live_partial") {
      badgeText = "部分实时 + 基准补全";
      badgeCls = "pill-tag ok";
    }
    $("#daily_source_badge").attr("class", badgeCls).text(badgeText);

    var summaryHtml = "<strong>当日策略总评：</strong>" + escHtml(snap.summary || "");
    if (snap.error_note) {
      summaryHtml += '<br/><span class="grey-text text-darken-1" style="font-size:0.83rem;">提示：' + escHtml(snap.error_note) + "</span>";
    }
    $("#daily_summary_box").html(summaryHtml);

    var $tbody = $("#daily_strategy_table tbody");
    $tbody.empty();
    var indexedItems = items
      .map(function (it, idx) {
        return { item: it, origIdx: idx };
      })
      .filter(function (entry) {
        if (selectedDailyPool === "ALL") return true;
        if (selectedDailyPool === "C池·底部放量") {
          return entry.item.pool_type === "C池·底部放量" || !!entry.item.bottom_volume_matched;
        }
        return entry.item.pool_type === selectedDailyPool;
      });
    if (indexedItems.length === 0) {
      $tbody.html('<tr><td colspan="9" class="grey-text">当前策略筛选条件下暂无标的，可点击「全部策略」或右上角「立即更新今日策略」。</td></tr>');
      return;
    }

    indexedItems.forEach(function (entry) {
      var it = entry.item;
      var idx = entry.origIdx;
      var gradeStr = String(it.grade || "--");
      var gradeCls = "grade-C";
      if (gradeStr.indexOf("S") !== -1) gradeCls = "grade-S";
      else if (gradeStr.indexOf("A") !== -1) gradeCls = "grade-A";
      else if (gradeStr.indexOf("B") !== -1) gradeCls = "grade-B";

      var actionText = it.suggested_action || "--";
      var actionCls = "pill-tag";
      if (actionText.indexOf("放量") !== -1 || actionText.indexOf("建底仓") !== -1 || actionText.indexOf("底仓") !== -1 || actionText.indexOf("加仓") !== -1 || actionText.indexOf("配置") !== -1) {
        actionCls = "pill-tag ok";
      } else if (actionText.indexOf("回避") !== -1 || actionText.indexOf("止损") !== -1) {
        actionCls = "pill-tag danger";
      } else {
        actionCls = "pill-tag warn";
      }
      var liveDot = it.live_updated ? '<span class="pill-tag ok" style="margin:0;">实时</span>' : '<span class="pill-tag" style="margin:0;">基准</span>';
      var valParts = [];
      if (Number(it.pe) > 0) valParts.push("PE " + fmtNum(it.pe, 1) + "x");
      if (Number(it.pb) > 0) valParts.push("PB " + fmtNum(it.pb, 2) + "x");
      if (Number(it.gxl) > 0) valParts.push("股息 " + fmtNum(it.gxl, 1) + "%");
      var valNote = valParts.length > 0 ? valParts.join(" · ") : "--";
      var volBadgeHtml = "";
      if (it.bottom_volume_matched) {
        volBadgeHtml = '<br/><span class="pill-tag vol-hot" style="margin:3px 0 0 0;">' + escHtml(it.volume_signal || ("底部放量 " + fmtNum(it.volume_ratio, 2) + "x")) + "</span>";
      } else if (it.volume_signal) {
        volBadgeHtml = '<br/><span class="grey-text" style="font-size:0.75rem;">' + escHtml(it.volume_signal) + "</span>";
      }

      $tbody.append(
        "<tr>" +
          '<td><span class="stock-code-chip">' + escHtml(it.code) + "</span></td>" +
          "<td><strong>" + escHtml(it.name) + "</strong><br/>" + liveDot + "</td>" +
          "<td>" + poolTagHtml(it.pool_type || "") + "<br/><span class='grey-text'>" + escHtml(it.industry || "--") + "</span></td>" +
          '<td><strong>' + fmtNum(it.total_score, 1) + '</strong> <span class="grade-badge ' + gradeCls + '">' + escHtml(gradeStr) + "</span></td>" +
          "<td><strong>¥" + fmtNum(it.price, 2) + "</strong><br/><span class='grey-text' style='font-size:0.78rem;'>" + escHtml(valNote) + "</span>" + volBadgeHtml + "</td>" +
          '<td><span class="' + actionCls + '">' + escHtml(actionText) + "</span><br/><strong>建议仓位 " + Number(it.plan_position || 0) + "%</strong></td>" +
          "<td>买区:" + escHtml(it.buy_zone || "--") + "<br/>止损:" + fmtNum(it.stop_loss, 2) + " / 目标:" + fmtNum(it.target_1, 2) + " (" + fmtNum(it.risk_reward_ratio, 2) + ":1)</td>" +
          '<td style="white-space:normal;max-width:210px;text-align:left;"><strong>' + escHtml(it.catalyst || "--") + "</strong><br/><span class='grey-text'>" + escHtml(it.catalyst_date || "") + "</span></td>" +
          "<td>" +
          '<a class="btn-flat ambush-small-btn red-text btn-daily-add-wl" data-idx="' + idx + '">+埋伏池</a>' +
          '<a class="btn-flat ambush-small-btn teal-text btn-daily-calc" data-idx="' + idx + '">343算仓</a>' +
          "</td>" +
        "</tr>"
      );
    });
  }

  $(document).on("click", ".daily-pool-filter-btn", function () {
    $(".daily-pool-filter-btn").removeClass("active");
    $(this).addClass("active");
    selectedDailyPool = $(this).data("pool") || "ALL";
    if (currentDailySnapshot) {
      renderDailySnapshot(currentDailySnapshot);
    }
  });

  function loadDailyStrategy(silent) {
    $.getJSON("/ambush/daily", function (res) {
      if (!res || res.Error) return;
      if (!dailyHistoryViewing) {
        renderDailySnapshot(res.Snapshot, res.NextRun);
      } else if (res.NextRun) {
        $("#daily_kpi_nextrun").text(res.NextRun);
      }
      renderDailyConfig(res.Config);
      renderDailyHistoryOptions(res.HistoryDates, dailyHistoryViewing ? $("#daily_history_select").val() : "");
      if (!silent && res.Snapshot && res.Snapshot.updated_at && $("#desktop_sync_status").length > 0) {
        $("#desktop_sync_status").attr("title", "最近策略更新：" + res.Snapshot.updated_at);
      }
      if (res.Refreshing) {
        setTimeout(function () {
          loadDailyStrategy(true);
        }, 2000);
      }
    });
  }

  function refreshDailyStrategy() {
    var $btn = $("#daily_refresh_btn");
    $btn.addClass("disabled");
    M.toast({ html: "正在拉取最新行情并更新今日低位埋伏策略..." });
    $.ajax({
      url: "/ambush/daily/refresh",
      type: "post",
      success: function (res) {
        $btn.removeClass("disabled");
        if (!res || res.Error) {
          showErr((res && res.Error) || "今日策略更新失败");
          return;
        }
        dailyHistoryViewing = false;
        renderDailySnapshot(res.Snapshot, res.NextRun);
        renderDailyConfig(res.Config);
        renderDailyHistoryOptions(res.HistoryDates, "");
        M.toast({ html: "今日策略已更新（" + ((res.Snapshot && res.Snapshot.updated_at) || "刚刚") + "）" });
      },
      error: function () {
        $btn.removeClass("disabled");
        showErr("请求今日策略刷新接口失败");
      },
    });
  }

  $("#daily_refresh_btn").click(refreshDailyStrategy);

  $("#daily_toggle_cfg_btn").click(function () {
    $("#daily_cfg_panel").toggleClass("hide");
  });

  $("#daily_cfg_save_btn").click(function () {
    var times = ($("#daily_cfg_times").val() || "")
      .split(/[,，\s]+/)
      .map(function (s) { return $.trim(s); })
      .filter(Boolean);
    var codes = ($("#daily_cfg_codes").val() || "")
      .split(/[,，\s]+/)
      .map(function (s) { return $.trim(s).toUpperCase(); })
      .filter(Boolean);
    var payload = {
      auto_update_enabled: $("#daily_cfg_enabled").is(":checked"),
      update_times: times,
      update_on_startup_if_stale: $("#daily_cfg_startup").is(":checked"),
      tracked_codes: codes,
      include_market_scan: $("#daily_cfg_scan").is(":checked"),
    };
    $.ajax({
      url: "/ambush/daily/config",
      type: "post",
      contentType: "application/json",
      data: JSON.stringify(payload),
      success: function (res) {
        if (!res || res.Error) {
          showErr((res && res.Error) || "保存定时配置失败");
          return;
        }
        renderDailyConfig(res.Config);
        if (res.NextRun) $("#daily_kpi_nextrun").text(res.NextRun);
        M.toast({ html: "每日自动更新配置已保存并生效" });
      },
      error: function () {
        showErr("保存定时配置请求失败");
      },
    });
  });

  $("#daily_history_select").change(function () {
    var d = $(this).val();
    if (!d) {
      dailyHistoryViewing = false;
      loadDailyStrategy(true);
      return;
    }
    dailyHistoryViewing = true;
    $.getJSON("/ambush/daily/history?date=" + encodeURIComponent(d), function (res) {
      if (!res || res.Error || !res.Snapshot) {
        showErr((res && res.Error) || "加载历史策略失败");
        return;
      }
      renderDailySnapshot(res.Snapshot);
      M.toast({ html: "正在查看 " + d + " 历史归档策略" });
    });
  });

  $(document).on("click", ".btn-daily-add-wl", function () {
    if (!currentDailySnapshot || !Array.isArray(currentDailySnapshot.items)) return;
    var it = currentDailySnapshot.items[Number($(this).data("idx"))];
    if (!it) return;
    openWatchlistModal({
      code: it.code,
      name: it.name,
      industry: it.industry || "其他",
      pool: it.pool_type || "A池·景气反转",
      stage: "观察哨",
      position: it.plan_position || 15,
      catalyst: it.catalyst || "",
      catalystDate: it.catalyst_date || addDaysStr(30),
      entryDate: "",
      buyZone: it.buy_zone || "",
      price: it.price || 0,
      stopLoss: it.stop_loss || 0,
      target1: it.target_1 || 0,
      thesis: it.thesis || "",
    });
  });

  $(document).on("click", ".btn-daily-calc", function () {
    if (!currentDailySnapshot || !Array.isArray(currentDailySnapshot.items)) return;
    var it = currentDailySnapshot.items[Number($(this).data("idx"))];
    if (!it) return;
    fillCalculator({
      name: it.name + " (" + it.code + ")",
      price: it.price,
      stopLoss: it.stop_loss,
      breakout: it.breakout,
      target1: it.target_1,
      tradeType: (it.pool_type || "").indexOf("B池") !== -1 ? "event" : "reversal",
    });
    switchMainTab("tab_calculator");
  });

  $("#daily_sync_to_wl_btn").click(function () {
    if (!currentDailySnapshot || !Array.isArray(currentDailySnapshot.items) || currentDailySnapshot.items.length === 0) {
      M.toast({ html: "今日策略暂无可同步的标的" });
      return;
    }
    var added = 0;
    var updated = 0;
    currentDailySnapshot.items.forEach(function (it) {
      var exist = watchlist.find(function (w) {
        return String(w.code || "").toUpperCase() === String(it.code || "").toUpperCase();
      });
      if (exist) {
        exist.name = it.name;
        exist.price = it.price;
        exist.buyZone = it.buy_zone || exist.buyZone;
        exist.stopLoss = it.stop_loss || exist.stopLoss;
        exist.target1 = it.target_1 || exist.target1;
        updated++;
      } else {
        watchlist.push({
          id: "daily_" + (it.pure_code || Date.now()),
          code: it.code,
          name: it.name,
          industry: it.industry || "其他",
          pool: it.pool_type || "A池·景气反转",
          stage: "观察哨",
          position: it.plan_position || 15,
          catalyst: it.catalyst || "",
          catalystDate: it.catalyst_date || addDaysStr(30),
          entryDate: "",
          buyZone: it.buy_zone || "",
          price: it.price || 0,
          stopLoss: it.stop_loss || 0,
          target1: it.target_1 || 0,
          thesis: it.thesis || "",
        });
        added++;
      }
    });
    saveJson(STORAGE_KEYS.watchlist, watchlist);
    renderWatchlist();
    M.toast({ html: "已同步今日策略至埋伏池（新增 " + added + " 只，更新 " + updated + " 只）" });
  });

  // ==================== 初始渲染 & 本地磁盘同步 ====================
  renderRegimeBar();
  renderWatchlist();
  runPositionCalculator();
  renderSopChecklist();
  renderJournal();
  loadDailyStrategy(true);

  // 每 60 秒静默检查后端每日定时任务是否产出了新的今日策略
  setInterval(function () {
    if (!dailyHistoryViewing) {
      loadDailyStrategy(true);
    }
  }, 60000);

  // 启动时从本地磁盘状态文件同步（客户端跨重启持久保存）
  $.getJSON("/ambush/state", function (res) {
    if (!res || res.Error) return;
    if ($("#desktop_sync_status").length > 0 && res.FilePath) {
      $("#desktop_sync_status").text("本地数据文件：" + res.FilePath);
    }
    if (res.Exists && res.State) {
      var st = res.State;
      if (st.regime && REGIMES[st.regime]) {
        currentRegimeKey = st.regime;
        localStorage.setItem(STORAGE_KEYS.regime, JSON.stringify(currentRegimeKey));
      }
      if (Number(st.capital) > 0) {
        savedCapital = Number(st.capital);
        $("#calc_total_capital").val(savedCapital);
        localStorage.setItem(STORAGE_KEYS.capital, JSON.stringify(savedCapital));
      }
      if (Array.isArray(st.watchlist) && st.watchlist.length > 0) {
        watchlist = st.watchlist;
        localStorage.setItem(STORAGE_KEYS.watchlist, JSON.stringify(watchlist));
      }
      if (Array.isArray(st.journal)) {
        journal = st.journal;
        localStorage.setItem(STORAGE_KEYS.journal, JSON.stringify(journal));
      }
      if (st.sop && typeof st.sop === "object") {
        sopState = st.sop;
        localStorage.setItem(STORAGE_KEYS.sop, JSON.stringify(sopState));
      }
      renderRegimeBar();
      renderWatchlist();
      runPositionCalculator();
      renderSopChecklist();
      renderJournal();
    } else {
      scheduleDiskSync();
    }
  });

  // 暴露给桌面客户端菜单与键盘快捷键（Ctrl/Cmd + 1~6, Ctrl/Cmd + U）
  window.investoolAmbush = {
    switchTab: switchMainTab,
    refreshDailyStrategy: refreshDailyStrategy,
  };
  var tabOrder = ["tab_daily", "tab_diagnose", "tab_screener", "tab_watchlist", "tab_calculator", "tab_sop"];
  $(document).on("keydown", function (e) {
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey) {
      var idx = Number(e.key) - 1;
      if (idx >= 0 && idx < tabOrder.length) {
        e.preventDefault();
        switchMainTab(tabOrder[idx]);
      } else if (String(e.key || "").toLowerCase() === "u") {
        e.preventDefault();
        switchMainTab("tab_daily");
        refreshDailyStrategy();
      }
    }
  });
  if (window.investoolDesktop && typeof window.investoolDesktop.onSwitchTab === "function") {
    window.investoolDesktop.onSwitchTab(function (tabId) {
      if (tabId) switchMainTab(tabId);
    });
  }
  if (window.investoolDesktop && typeof window.investoolDesktop.onRefreshDaily === "function") {
    window.investoolDesktop.onRefreshDaily(function () {
      refreshDailyStrategy();
    });
  }
});
