(() => {
  "use strict";

  const params = new URLSearchParams(window.location.search);
  const rawPage = params.get("page") || "home";
  // `*-narrow` 只是预览截图名，页面逻辑仍用去掉后缀的场景名。
  const page = rawPage.replace(/-narrow$/, "");
  const forcedScope = params.get("scope") || (page === "home-member" ? "示例成员A" : "");
  let initialScopeUsed = false;
  const w = (yuan) => Math.round(yuan * 100);

  // Fixtures are dated 2026-10-18. Freeze the browser clock there so relative
  // dates (staleness, loan next payments) stay consistent across previews.
  const RealDate = Date;
  const MOCK_NOW = new RealDate(2026, 9, 18, 12, 0, 0).getTime();
  class MockDate extends RealDate {
    constructor(...args) {
      super(...(args.length ? args : [MOCK_NOW]));
    }
    static now() { return MOCK_NOW; }
  }
  window.Date = MockDate;
  async function waitFor(check, timeout = 8000) {
    if (check()) return;
    await new Promise((resolve, reject) => {
      const observer = new MutationObserver(() => {
        if (!check()) return;
        observer.disconnect();
        clearTimeout(timer);
        resolve();
      });
      const timer = setTimeout(() => {
        observer.disconnect();
        reject(new Error("预览等待超时"));
      }, timeout);
      observer.observe(document.body, { subtree: true, childList: true, attributes: true });
    });
  }

  const previewColors = params.get("colors") === "green_up" ? "green_up" : "red_up";
  const prefs = { confirm_large_changes: false, up_down_colors: previewColors };
  const overview = {
    include_real_estate: true,
    as_of: "2026-10-18",
    net_cents: w(1260000),
    assets_cents: w(2546800),
    liabilities_cents: w(1286800),
    change_cents: w(54000),
    change_percent: 4.48,
    comparable_change_cents: w(24000),
    comparable_change_percent: 1.99,
    onboarding_cents: w(30000),
    transfer_cents: w(5000),
    market_change_cents: w(19000),
    market_change_percent: 1.58,
    pending_count: 3,
    stale_after_days: 14,
    empty: false,
    history: [
      { as_of: "2026-05-18", value_cents: w(1102000) },
      { as_of: "2026-06-18", value_cents: w(1148000), comparable_change_cents: w(46000) },
      { as_of: "2026-07-18", value_cents: w(1196000), comparable_change_cents: w(48000) },
      { as_of: "2026-08-18", value_cents: w(1180000), comparable_change_cents: w(-16000) },
      { as_of: "2026-09-18", value_cents: w(1206000), comparable_change_cents: w(26000) },
      { as_of: "2026-10-18", value_cents: w(1260000), onboarding_cents: w(30000), comparable_change_cents: w(24000), transfer_cents: w(5000), market_change_cents: w(19000) },
    ],
    asset_classes: {
      total_cents: w(2546800),
      classes: [
        {
          category: 1,
          name: "现金",
          amount_cents: w(42800),
          items: [
            { account_id: "acc_cash", account_name: "示例现金", name: "示例现金", amount_cents: w(42800) },
          ],
        },
        {
          category: 2,
          name: "A 股",
          amount_cents: w(1683066.5),
          items: [
            { account_id: "acc_fund_core", account_name: "示例组合C", name: "虚构成长混合", code: "000001", amount_cents: w(684205.5) },
            { account_id: "acc_dividend", account_name: "示例组合B", name: "虚构红利ETF", code: "510002", amount_cents: w(612340.6) },
            { account_id: "acc_growth", account_name: "示例组合A", name: "虚构科技A", code: "600001", amount_cents: w(226400.4) },
            { account_id: "acc_growth", account_name: "示例组合A", name: "虚构宽基ETF", code: "510001", amount_cents: w(160120) },
          ],
        },
        {
          category: 3,
          name: "境内债券",
          amount_cents: w(820933.5),
          items: [
            { account_id: "acc_fund_core", account_name: "示例组合C", name: "虚构稳健债券", code: "000003", amount_cents: w(820933.5) },
          ],
        },
      ],
    },
    accounts: [
      {
        account_id: "acc_broker",
        name: "示例证券账户",
        type: "stock",
        as_of: "2026-10-18",
        value_cents: 0,
        share_percent: 0,
        items: [],
        parent_id: "",
        has_children: true,
      },
      {
        account_id: "acc_growth",
        name: "示例组合A",
        type: "stock",
        as_of: "2026-10-18",
        value_cents: w(386520.4),
        share_percent: 15.18,
        items: [
          { name: "虚构科技A", code: "600001", quantity: "4200", market_value_cents: w(226400.4), cost_cents: w(180000) },
          { name: "虚构宽基ETF", code: "510001", quantity: "125000", market_value_cents: w(160120), cost_cents: w(175000) },
        ],
        parent_id: "acc_broker",
        has_children: false,
      },
      {
        account_id: "acc_dividend",
        name: "示例组合B",
        type: "stock",
        as_of: "2026-10-18",
        value_cents: w(612340.6),
        share_percent: 24.04,
        items: [
          { name: "虚构红利ETF", code: "510002", quantity: "188000", market_value_cents: w(612340.6) },
        ],
        plan: { base_units: "150", unit_cents: w(1000), targets: { "510002": "2" }, units: { "510002": "1.5" } },
        parent_id: "acc_broker",
        has_children: false,
      },
      {
        account_id: "acc_fund",
        name: "示例基金账户",
        type: "fund",
        as_of: "2026-10-18",
        value_cents: 0,
        share_percent: 0,
        items: [],
        parent_id: "",
        has_children: true,
      },
      {
        account_id: "acc_fund_core",
        name: "示例组合C",
        type: "fund",
        as_of: "2026-09-01",
        value_cents: w(1505139),
        share_percent: 59.1,
        items: [
          { name: "虚构成长混合", code: "000001", quantity: "32000.50", market_value_cents: w(684205.5), cost_cents: w(600000) },
          { name: "虚构稳健债券", code: "000003", quantity: "68000", market_value_cents: w(820933.5), cost_cents: w(860000) },
        ],
        plan: { base_units: "150", unit_cents: w(1000), targets: { "000001": "20", "000003": "10" }, units: { "000001": "8.5", "000003": "2.5" } },
        parent_id: "acc_fund",
        has_children: false,
      },
      { account_id: "acc_unknown", parent_id: "acc_fund", as_of: "2026-10-18", value_cents: 0, items: [] },
      { account_id: "acc_big", parent_id: "acc_fund", as_of: "2026-10-17", value_cents: w(12345678.9), items: [] },
      {
        account_id: "acc_cash",
        name: "示例现金",
        type: "cash",
        as_of: "2026-10-18",
        value_cents: w(42800),
        share_percent: 1.68,
        cash_cents: w(42800),
        transfer_cents: w(5000),
        source_note: "内部转账：来自「示例备用账户」 · 备注：虚构备用金调拨",
        items: [],
        parent_id: "",
        has_children: false,
      },
      { account_id: "acc_home", name: "示例房产", type: "other", classification: "real_estate",
        as_of: "2026-09-01", value_cents: w(800000), items: [] },
      { account_id: "acc_card", as_of: "2026-10-18", value_cents: w(-1200), items: [] },
      { account_id: "acc_card_zero", name: "示例零元信用卡", type: "liability", as_of: "2026-10-18", value_cents: 0, items: [] },
      { account_id: "acc_new", name: "示例备用账户", type: "other", value_cents: 0, items: [] },
      {
        account_id: "acc_loan",
        classification: "real_estate",
        name: "示例房贷",
        type: "liability",
        as_of: "2026-10-18",
        value_cents: w(-1286800),
        share_percent: -50.53,
        items: [],
        parent_id: "",
        has_children: false,
        loan: {
          balance_cents: w(1286800),
          remaining_periods: 214,
          next_date: "2026-11-08",
          next_payment_cents: w(7286.42),
          remaining_interest_cents: w(278615.2),
          paid_periods: 26,
          paid_principal_cents: w(213200),
          paid_interest_cents: w(80300),
          paid_total_cents: w(293500),
        },
      },
    ],
  };

  const changeExplanation = {
    from: "2026-09-18",
    to: "2026-10-18",
    from_net_cents: w(1206000),
    to_net_cents: w(1260000),
    change_cents: w(54000),
    onboarding_cents: w(30000),
    comparable_change_cents: w(24000),
    transfer_cents: w(5000),
    market_change_cents: w(19000),
    note: "按前后两次已确认快照估算；份额变化按期末价格视为净买入/卖出，价格影响为差额。显式记录的转入/转出已从涨跌中剔除。",
    accounts: [
      {
        account_id: "acc_new_fund",
        name: "示例新组合",
        type: "fund",
        from_total_cents: 0,
        to_total_cents: w(30000),
        change_cents: w(30000),
        cash_change_cents: 0,
        holdings_change_cents: w(30000),
        onboarded: true,
        items: [],
      },
      {
        account_id: "acc_growth",
        name: "示例组合A",
        type: "stock",
        from_total_cents: w(360000),
        to_total_cents: w(386520.4),
        change_cents: w(26520.4),
        cash_change_cents: 0,
        holdings_change_cents: w(26520.4),
        items: [
          { name: "虚构科技A", code: "600001", from_quantity: "4000", to_quantity: "4200", from_value_cents: w(210000), to_value_cents: w(226400.4), change_cents: w(16400.4), estimated_flow_cents: w(10550), estimated_price_effect_cents: w(5850.4), status: "priced" },
          { name: "虚构宽基ETF", code: "510001", from_quantity: "120000", to_quantity: "125000", from_value_cents: w(150000), to_value_cents: w(160120), change_cents: w(10120), estimated_flow_cents: w(6262.5), estimated_price_effect_cents: w(3857.5), status: "priced" },
          { name: "虚构新发基金", code: "000021", to_quantity: "3000", to_value_cents: w(5000), change_cents: w(5000), estimated_flow_cents: w(5000), estimated_price_effect_cents: 0, status: "new" },
          { name: "虚构待补份额", code: "000022", from_quantity: "800", from_value_cents: w(8000), to_value_cents: w(3000), change_cents: w(-5000), status: "unpriced" },
        ],
      },
      {
        account_id: "acc_cash",
        name: "示例现金",
        type: "cash",
        from_total_cents: w(39661),
        to_total_cents: w(42800),
        change_cents: w(3139),
        cash_change_cents: w(3139),
        holdings_change_cents: 0,
        transfer_cents: w(5000),
        market_change_cents: w(-1861),
        items: [],
      },
      {
        account_id: "acc_dividend",
        name: "示例组合B",
        type: "stock",
        from_total_cents: w(618000),
        to_total_cents: w(612340.6),
        change_cents: w(-5659.4),
        cash_change_cents: 0,
        holdings_change_cents: w(-5659.4),
        items: [
          { name: "虚构红利ETF", code: "510002", from_quantity: "190000", to_quantity: "188000", from_value_cents: w(618000), to_value_cents: w(612340.6), change_cents: w(-5659.4), estimated_flow_cents: w(-6462.6), estimated_price_effect_cents: w(803.2), status: "priced" },
        ],
      },
    ],
  };

  const purposes = [
    { id: "emergency", name: "应急金", total_cents: w(32000), target_cents: w(50000), percent: 64 },
    { id: "investment", name: "长期投资", total_cents: w(1210000), target_cents: w(1000000), percent: 121 },
    { id: "retirement", name: "养老", total_cents: w(600000) },
    { id: "education", name: "子女教育", total_cents: 0 },
    { id: "daily", name: "日常开销", total_cents: w(6000), other_totals_cents: {USD: 27500} },
    { id: "unclassified", name: "未分类", total_cents: w(880644) },
  ];

  const purposeChanges = [];
  const accountTree = {
    owners: ["示例成员A", "示例成员B"],
    accounts: [
      { id: "acc_broker", platform: "示例证券平台 A", purpose_id: "investment", name: "示例证券账户", type: "stock", currency: "CNY", owner: "示例成员A", parent_id: "", archived: false, has_snapshots: false, has_children: true, child_count: 3 },
      { id: "acc_fund", platform: "示例基金平台 B", name: "示例基金账户", type: "fund", currency: "CNY", owner: "示例成员A", parent_id: "", archived: false, has_snapshots: false, has_children: true, child_count: 3 },
      { id: "acc_cash", purpose_id: "emergency", platform: "示例存款平台 C", name: "示例现金", type: "cash", currency: "CNY", owner: "示例成员B", parent_id: "", archived: false, has_snapshots: true, has_children: false, child_count: 0, latest_value_cents: w(42800), latest_as_of: "2026-10-03", can_update_amount: true },
      { id: "acc_home", name: "示例房产", type: "other", classification: "real_estate", currency: "CNY", has_snapshots: true, latest_value_cents: w(800000), latest_as_of: "2026-09-01", can_update_amount: true },
      { id: "acc_lend", name: "示例借出", type: "other", currency: "CNY", owner: "示例成员A", parent_id: "", purpose_id: "unclassified", archived: false, has_snapshots: true, latest_value_cents: w(80644), latest_as_of: "2026-09-01" },
      { id: "acc_loan", platform: "示例贷款平台 D", name: "示例房贷", type: "liability", classification: "real_estate", currency: "CNY", has_snapshots: true, latest_value_cents: w(-1286800), latest_as_of: "2026-10-18" },
      { id: "acc_card", name: "示例信用账户", platform: "示例支付平台 E", type: "liability", classification: "credit_card", currency: "CNY", has_snapshots: true, latest_value_cents: w(-1200), latest_as_of: "2026-10-18", can_update_amount: true },
      { id: "acc_card_zero", name: "示例零元信用卡", platform: "示例支付平台 F", type: "liability", classification: "credit_card", currency: "CNY", has_snapshots: true, latest_value_cents: 0, latest_as_of: "2026-10-18", can_update_amount: true },
      { id: "acc_archive", name: "示例旧账户", type: "other", currency: "CNY", owner: "示例成员A", parent_id: "", archived: true, has_snapshots: false, has_children: false, child_count: 0 },
      { id: "acc_new", name: "示例备用账户", type: "other", currency: "CNY", owner: "", parent_id: "", archived: false, has_snapshots: false, has_children: false, child_count: 0, can_update_amount: true },
    ],
    portfolios: [
      { id: "acc_growth", name: "示例组合A", type: "stock", currency: "CNY", owner: "示例成员A", parent_id: "acc_broker", archived: false, has_snapshots: true, has_children: false, child_count: 0, latest_value_cents: w(386520.4), latest_as_of: "2026-10-18" },
      { id: "acc_dividend", name: "示例组合B", type: "stock", currency: "CNY", owner: "示例成员A", parent_id: "acc_broker", archived: false, has_snapshots: true, has_children: false, child_count: 0, latest_value_cents: w(612340.6), latest_as_of: "2026-10-18" },
      { id: "acc_watch", name: "示例旧组合", type: "stock", currency: "CNY", owner: "示例成员A", parent_id: "acc_broker", archived: true, has_snapshots: false, has_children: false, child_count: 0 },
      { id: "acc_fund_core", name: "示例组合C", type: "fund", currency: "CNY", owner: "示例成员A", parent_id: "acc_fund", archived: false, has_snapshots: true, has_children: false, child_count: 0, latest_value_cents: w(1505139), latest_as_of: "2026-09-01" },
      { id: "acc_unknown", name: "示例待核对组合", type: "fund", currency: "CNY", owner: "示例成员A", parent_id: "acc_fund", archived: false, has_snapshots: true, has_children: false, child_count: 0, latest_value_cents: 0, latest_as_of: "2026-10-18" },
      { id: "acc_big", name: "示例大额组合", type: "mixed", currency: "CNY", owner: "示例成员A", parent_id: "acc_fund", archived: false, has_snapshots: true, has_children: false, child_count: 0, latest_value_cents: w(12345678.9), latest_as_of: "2026-10-17" },
    ],
  };

  const familyMembers = [
    { id: "mem_preview_a", name: "示例成员A", position: 0, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z" },
    { id: "mem_preview_b", name: "示例成员B", position: 1, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z" },
  ];

  // 收支预览数据：2026-07 到 2026-10，含一笔给孩子的内部转账，用来验证它不计入收支。
  const cashFlows = [
    { id: "cf_preview_01", month: "2026-07", member: "示例成员A", direction: "income", category: "工资", amount_cents: w(28000), note: "虚构月薪", source: "manual", occurred_on: "2026-07-10" },
    { id: "cf_preview_02", month: "2026-07", member: "示例成员A", direction: "expense", category: "生活", amount_cents: w(6200), note: "虚构超市与日用", source: "manual" },
    { id: "cf_preview_03", month: "2026-07", member: "示例成员A", direction: "expense", category: "居住", amount_cents: w(7286.42), note: "虚构房贷月供", source: "manual" },
    { id: "cf_preview_04", month: "2026-07", member: "示例成员A", direction: "transfer", category: "内部转账", amount_cents: w(5000), note: "给秋宝的账户", source: "manual" },
    { id: "cf_preview_05", month: "2026-08", member: "示例成员A", direction: "income", category: "工资", amount_cents: w(28000), note: "虚构月薪", source: "manual", occurred_on: "2026-08-10" },
    { id: "cf_preview_06", month: "2026-08", member: "示例成员B", direction: "income", category: "奖金", amount_cents: w(6000), note: "虚构季度奖", source: "manual" },
    { id: "cf_preview_07", month: "2026-08", member: "示例成员A", direction: "expense", category: "教育", amount_cents: w(4200), note: "虚构课外班", source: "manual" },
    { id: "cf_preview_08", month: "2026-08", member: "示例成员A", direction: "expense", category: "餐饮", amount_cents: w(2350), note: "", source: "manual" },
    { id: "cf_preview_09", month: "2026-08", member: "示例成员B", direction: "expense", category: "旅行", amount_cents: w(8800), note: "虚构短途旅行", source: "manual" },
    { id: "cf_preview_10", month: "2026-09", member: "示例成员A", direction: "income", category: "工资", amount_cents: w(28000), note: "虚构月薪", source: "manual", occurred_on: "2026-09-10" },
    { id: "cf_preview_11", month: "2026-09", member: "示例成员A", direction: "income", category: "分红", amount_cents: w(1250), note: "虚构基金分红", source: "manual" },
    { id: "cf_preview_12", month: "2026-09", member: "示例成员A", direction: "expense", category: "生活", amount_cents: w(5400), note: "", source: "manual" },
    { id: "cf_preview_13", month: "2026-09", member: "示例成员A", direction: "expense", category: "医疗", amount_cents: w(1600), note: "虚构体检", source: "manual" },
    { id: "cf_preview_14", month: "2026-09", member: "示例成员B", direction: "expense", category: "人情", amount_cents: w(2000), note: "虚构礼金", source: "manual" },
    { id: "cf_preview_15", month: "2026-10", member: "示例成员A", direction: "income", category: "工资", amount_cents: w(28000), note: "虚构月薪", source: "manual", occurred_on: "2026-10-10" },
    { id: "cf_preview_16", month: "2026-10", member: "示例成员A", direction: "expense", category: "生活", amount_cents: w(7100), note: "虚构换季采购", source: "manual", external_id: "wechat:4200000000000000099" },
    { id: "cf_preview_17", month: "2026-10", member: "示例成员A", direction: "expense", category: "交通", amount_cents: w(980), note: "", source: "manual" },
    { id: "cf_preview_18", month: "2026-10", member: "示例成员B", direction: "transfer", category: "内部转账", amount_cents: w(3000), note: "家庭共同账户", source: "manual" },
  ];

  const wechatImportSample = `微信支付账单明细,,,,,,,,
微信昵称：[示例昵称],,,,,,,,
,,,,,,,,
----------------------微信支付账单明细列表--------------------,,,,,,,,
交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注
2026-10-05 12:30:45,商户消费,虚构超市,"虚构商品,大包装",支出,¥28.50,零钱,支付成功,4200000000000000101,1000000101,/
2026-10-08 20:10:00,商户消费,虚构商店,虚构大件,支出,¥7100.00,零钱,支付成功,4200000000000000099,1000000099,/
2026-10-10 09:00:00,微信红包,示例好友,/,收入,¥200.00,零钱,已存入零钱,4200000000000000102,/,/
2026-10-12 18:20:00,零钱通转入,零钱通,转入零钱通,不计收支,¥50.00,零钱,支付成功,4200000000000000103,/,/
2026-10-99 12:00:00,商户消费,虚构小店,虚构商品,支出,¥10.00,零钱,支付成功,4200000000000000104,1000000104,/
`;

  function cashFlowTotals(items) {
    const totals = { income_cents: 0, expense_cents: 0, net_cents: 0, transfer_cents: 0, entries: items.length };
    for (const item of items) {
      if (item.direction === "income") totals.income_cents += item.amount_cents;
      else if (item.direction === "expense") totals.expense_cents += item.amount_cents;
      else totals.transfer_cents += item.amount_cents;
    }
    totals.net_cents = totals.income_cents - totals.expense_cents;
    return totals;
  }

  function cashFlowFiltered(filter = {}) {
    return cashFlows
      .filter(item => !filter.from_month || item.month >= filter.from_month)
      .filter(item => !filter.to_month || item.month <= filter.to_month)
      .filter(item => !filter.member || item.member === filter.member)
      .filter(item => !filter.direction || item.direction === filter.direction)
      .filter(item => !filter.category || item.category === filter.category)
      .sort((a, b) => (a.month === b.month ? 0 : a.month < b.month ? 1 : -1)
        || String(b.occurred_on || "").localeCompare(String(a.occurred_on || "")));
  }

  function cashFlowPage(filter = {}) {
    if (page === "cash-flows-empty") {
      return { members: familyMembers, list: { items: [], totals: cashFlowTotals([]) },
        summary: { group_by: "month", groups: [], grand: cashFlowTotals([]) } };
    }
    const items = cashFlowFiltered(filter);
    const groups = new Map();
    for (const item of items) {
      const bucket = groups.get(item.month) || [];
      bucket.push(item);
      groups.set(item.month, bucket);
    }
    return {
      members: familyMembers,
      list: { items, totals: cashFlowTotals(items) },
      summary: {
        group_by: "month",
        groups: [...groups.entries()].sort((a, b) => a[0].localeCompare(b[0]))
          .map(([key, rows]) => ({ key, ...cashFlowTotals(rows) })),
        grand: cashFlowTotals(items),
      },
    };
  }

  function effectiveAccountTree() {
    const parents = new Map(accountTree.accounts.map(account => [account.id, account]));
    const portfolios = accountTree.portfolios.map((portfolio) => ({
      ...portfolio,
      platform: parents.get(portfolio.parent_id)?.platform || "",
      owner: parents.get(portfolio.parent_id)?.owner || "",
      purpose_id: portfolio.purpose_id || parents.get(portfolio.parent_id)?.purpose_id || "unclassified",
      inherits_purpose: !portfolio.purpose_id,
    }));
    const accounts = accountTree.accounts.map((account) => {
      const children = portfolios.filter((portfolio) => portfolio.parent_id === account.id && portfolio.latest_value_cents != null);
      if (!children.length) return { purpose_id: "unclassified", ...account };
      return {
        purpose_id: "unclassified", ...account,
        latest_value_cents: children.reduce((total, portfolio) => total + portfolio.latest_value_cents, 0),
        latest_as_of: children.reduce((latest, portfolio) => portfolio.latest_as_of > latest ? portfolio.latest_as_of : latest, ""),
      };
    });
    const items = [...accounts, ...portfolios];
    const members = familyMembers
      .slice()
      .sort((a, b) => a.position - b.position)
      .map(member => ({
        ...member,
        account_count: items.filter(item => (item.owner || "") === member.name).length,
      }));
    return {
      ...accountTree,
      purposes,
      accounts,
      portfolios,
      members,
    };
  }

  function syncPurposePercent(purpose) {
    if (purpose.target_cents == null) delete purpose.percent;
    else purpose.percent = purpose.total_cents * 100 / purpose.target_cents;
  }

  function applyPurposeChange(change) {
    const items = [...accountTree.accounts, ...accountTree.portfolios];
    if (change.action === "assign") {
      const before = effectiveAccountTree();
      const rawByID = new Map(items.map(item => [item.id, item]));
      const item = rawByID.get(change.account_id);
      if (!item) throw new Error("账户不存在");
      item.purpose_id = change.inherit ? null : change.after.id;
      const after = effectiveAccountTree();
      const beforeByID = new Map([...before.accounts, ...before.portfolios].map(entry => [entry.id, entry]));
      const touched = new Set();
      for (const next of [...after.accounts, ...after.portfolios]) {
        const prev = beforeByID.get(next.id);
        if (!prev || prev.purpose_id === next.purpose_id) continue;
        const raw = rawByID.get(next.id);
        if (!raw || raw.archived || next.archived || next.type === "liability") continue;
        const cents = raw.latest_value_cents || 0;
        if (!cents) continue;
        const from = purposes.find(p => p.id === prev.purpose_id);
        const to = purposes.find(p => p.id === next.purpose_id);
        if (from) { from.total_cents = Math.max(0, (from.total_cents || 0) - cents); touched.add(from); }
        if (to) { to.total_cents = (to.total_cents || 0) + cents; touched.add(to); }
      }
      for (const purpose of touched) syncPurposePercent(purpose);
      return;
    }
    const index = purposes.indexOf(change.before);
    if (change.action !== "create" && index < 0) throw new Error("用途已变化，请刷新后重新提交");
    if (change.action === "delete") {
      purposes.splice(index, 1);
      for (const item of items) {
        if (item.purpose_id === change.before.id) item.purpose_id = "unclassified";
      }
    } else {
      const purpose = { total_cents: 0, ...change.before, ...change.after };
      purpose.percent = purpose.target_cents ? 100 * purpose.total_cents / purpose.target_cents : null;
      if (change.action === "create") purposes.push(purpose);
      else purposes[index] = purpose;
    }
  }

  function overviewTotals(accounts) {
    const included = accounts.filter(a => !a.excluded);
    const assets = included.reduce((sum, a) => sum + Math.max(0, a.value_cents), 0);
    const debt = included.reduce((sum, a) => sum - Math.min(0, a.value_cents), 0);
    return { assets_cents: assets, liabilities_cents: debt, net_cents: assets - debt };
  }

  function currentOverview(scope = "") {
    const tree = effectiveAccountTree();
    const items = [...tree.accounts, ...tree.portfolios];
    const ownerOf = (id) => {
      const item = items.find(i => i.id === id);
      return item ? (item.owner || "") : "";
    };
    const accounts = overview.accounts.map(a => {
      const item = items.find(i => i.id === a.account_id);
      return {
        ...a,
        name: item?.name || a.name,
        type: item?.type || a.type,
        classification: item?.classification,
        archived: item?.archived,
        excluded: !overview.include_real_estate && item?.classification === "real_estate",
        owner: ownerOf(a.account_id),
      };
    }).filter(a => !a.archived);
    const inScope = (a, target) => {
      if (!target) return true;
      if (target === "__unowned__") return !a.owner;
      return a.owner === target;
    };
    const wholeTotals = overviewTotals(accounts);
    const scoped = accounts.filter(a => inScope(a, scope)).map(a => ({ ...a }));
    const totals = overviewTotals(scoped);
    const totalsByOwner = (target) => overviewTotals(accounts.filter(a => inScope(a, target)));
    const subtotals = new Map(scoped.filter(a => !a.parent_id).map(a => [a.account_id, a.value_cents]));
    for (const a of scoped.filter(a => a.parent_id)) {
      subtotals.set(a.parent_id, (subtotals.get(a.parent_id) ?? 0) + a.value_cents);
    }
    const amount = a => subtotals.get(a.account_id) ?? a.value_cents;
    scoped.sort((a, b) => amount(b) - amount(a) || a.name.localeCompare(b.name));
    for (const a of scoped) {
      a.share_percent = a.excluded || !totals.assets_cents ? 0 : a.value_cents / totals.assets_cents * 100;
    }
    const wholeNet = wholeTotals.net_cents;
    const baseHistory = overview.history.map(point => ({
      ...point,
      value_cents: point.value_cents + wholeNet - overview.net_cents,
    }));
    let history = baseHistory;
    if (scope) {
      const scale = wholeNet ? totals.net_cents / wholeNet : 0;
      history = baseHistory.map(point => ({ ...point, value_cents: Math.round(point.value_cents * scale) }));
    }
    const change = history.length >= 2 ? history.at(-1).value_cents - history.at(-2).value_cents : null;
    const previous = history.length >= 2 ? history.at(-2).value_cents : 0;
    const changePercent = change == null || !previous ? null : change / previous * 100;
    const onboarding = history.length >= 2 ? (history.at(-1).onboarding_cents || 0) : 0;
    const comparable = change == null ? null : change - onboarding;
    const comparablePercent = comparable == null || !previous ? null : comparable / previous * 100;
    const lastTransfer = history.length >= 2 ? (history.at(-1).transfer_cents || 0) : 0;
    const market = comparable == null ? null : comparable - lastTransfer;
    const marketPercent = market == null || !previous ? null : market / previous * 100;

    let assetClasses = overview.asset_classes;
    if (scope) {
      const classes = [];
      let classTotal = 0;
      for (const cls of overview.asset_classes.classes || []) {
        const classItems = (cls.items || []).filter(item => {
          const owner = ownerOf(item.account_id);
          return scope === "__unowned__" ? !owner : owner === scope;
        });
        const classAmount = classItems.reduce((sum, item) => sum + item.amount_cents, 0);
        if (classAmount > 0) {
          classes.push({ ...cls, amount_cents: classAmount, items: classItems });
          classTotal += classAmount;
        }
      }
      assetClasses = { total_cents: classTotal, classes };
    }

    const members = tree.members.map(member => {
      const part = totalsByOwner(member.name);
      return {
        id: member.id, name: member.name, scope: member.name,
        net_cents: part.net_cents, assets_cents: part.assets_cents, liabilities_cents: part.liabilities_cents,
        account_count: accounts.filter(a => a.owner === member.name).length,
      };
    });
    const unownedAccounts = accounts.filter(a => !a.owner);
    if (unownedAccounts.length > 0) {
      const part = totalsByOwner("__unowned__");
      members.push({
        name: "未归属", scope: "__unowned__", unowned: true,
        net_cents: part.net_cents, assets_cents: part.assets_cents, liabilities_cents: part.liabilities_cents,
        account_count: unownedAccounts.length,
      });
    }
    return {
      ...overview,
      scope,
      members,
      accounts: scoped,
      history,
      asset_classes: assetClasses,
      assets_cents: totals.assets_cents,
      liabilities_cents: totals.liabilities_cents,
      net_cents: totals.net_cents,
      change_cents: change,
      change_percent: changePercent,
      comparable_change_cents: comparable,
      comparable_change_percent: comparablePercent,
      onboarding_cents: onboarding,
      transfer_cents: lastTransfer,
      market_change_cents: market,
      market_change_percent: marketPercent,
      pending_count: pending.length + purposeChanges.length,
      empty: scoped.length === 0,
    };
  }

  const emptyDiff = {
    added: [],
    removed: [],
    quantity_changed: [],
    value_changed: [],
    cleared: [],
    cash_before_cents: null,
    cash_after_cents: null,
    total_before_cents: 0,
    total_after_cents: 0,
    total_delta_cents: 0,
  };

  const pending = [
    {
      snapshot_id: "snap_preview_01",
      account_id: "acc_growth",
      account_name: "示例证券账户 / 示例组合A",
      as_of: "2026-10-18",
      source: "efund_import",
      anomalies: [
        { code: "total_change", message: "账户总市值相对上次变化 28.6%，超过阈值 20%" },
        { code: "item_disappeared", message: "上次持有的「虚构消费基金」本次整条消失" },
      ],
      diff: {
        added: [{ name: "虚构新能源基金", code: "000021", quantity: "1200.00", market_value_cents: w(18240) }],
        removed: [{ name: "虚构消费基金", code: "000022", quantity: "3000.00", market_value_cents: w(8420.25) }],
        quantity_changed: [{ name: "虚构成长混合", old_quantity: "8200.00", new_quantity: "9000.00", old_value_cents: w(41000), new_value_cents: w(45000), delta_value_cents: w(4000) }],
        value_changed: [{ name: "虚构宽基ETF", old_value_cents: w(62000), new_value_cents: w(58400.3), delta_value_cents: w(-3599.7) }],
        cleared: [],
        cash_before_cents: null,
        cash_after_cents: null,
        total_before_cents: w(106000),
        total_after_cents: w(128500),
        total_delta_cents: w(22500),
      },
    },
    {
      snapshot_id: "snap_preview_02",
      account_id: "acc_fund_core",
      account_name: "示例基金账户 / 示例组合C",
      as_of: "2026-10-18",
      source: "mcp",
      anomalies: [
        { code: "item_disappeared", message: "上次持有的「虚构稳健债券」本次整条消失" },
      ],
      diff: {
        ...emptyDiff,
        removed: [{ name: "虚构稳健债券", code: "000003", quantity: "68000", market_value_cents: w(820933.5) }],
        total_before_cents: w(1505139),
        total_after_cents: w(684205.5),
        total_delta_cents: w(-820933.5),
      },
    },
    {
      snapshot_id: "snap_preview_03",
      account_id: "acc_cash",
      account_name: "示例现金",
      as_of: "2026-10-17",
      source: "manual",
      transfer_cents: w(-44000),
      source_note: "内部转账：转出至「示例备用账户」 · 备注：虚构备用金调拨",
      anomalies: [{ code: "negative", message: "现金余额为负数" }],
      diff: {
        ...emptyDiff,
        cash_before_cents: w(42800),
        cash_after_cents: w(-1200),
        total_before_cents: w(42800),
        total_after_cents: w(-1200),
        total_delta_cents: w(-44000),
      },
    },
  ];

  const transfers = [
    {
      id: "trf_preview_01",
      as_of: "2026-10-18",
      from_account_id: "acc_cash",
      from_account_name: "示例现金",
      to_account_id: "acc_new",
      to_account_name: "示例备用账户",
      amount_cents: w(2000),
      note: "虚构备用金调拨",
      status: "confirmed",
      from_snapshot_id: "snp_trf_preview_01_from",
      to_snapshot_id: "snp_trf_preview_01_to",
      created_at: "2026-10-18T02:00:00Z",
    },
    {
      id: "trf_preview_02",
      as_of: "2026-10-17",
      from_account_id: "acc_cash",
      from_account_name: "示例现金",
      to_account_id: "acc_new",
      to_account_name: "示例备用账户",
      amount_cents: w(500),
      note: "虚构日常备用",
      status: "pending",
      from_snapshot_id: "snp_trf_preview_02_from",
      to_snapshot_id: "snp_trf_preview_02_to",
      created_at: "2026-10-17T02:00:00Z",
    },
    {
      id: "trf_preview_03",
      as_of: "2026-10-10",
      from_account_id: "acc_cash",
      from_account_name: "示例现金",
      to_account_id: "acc_new",
      to_account_name: "示例备用账户",
      amount_cents: w(1000),
      note: "",
      status: "undone",
      from_snapshot_id: "snp_trf_preview_03_from",
      to_snapshot_id: "snp_trf_preview_03_to",
      created_at: "2026-10-10T02:00:00Z",
      undone_at: "2026-10-10T03:00:00Z",
    },
  ];

  const recurringPlans = [
    {
      id: "rpl_preview_01", name: "示例公积金缴存", kind: "deposit",
      from_account_id: "", from_account_name: "", to_account_id: "acc_cash", to_account_name: "示例现金",
      amount_cents: w(4250), day_of_month: 22, start_month: "2026-09", active: true, note: "每月缴存",
      created_at: "2026-09-01T00:00:00Z", updated_at: "2026-09-01T00:00:00Z",
    },
    {
      id: "rpl_preview_02", name: "示例稳钱定投", kind: "transfer",
      from_account_id: "acc_cash", from_account_name: "示例现金",
      to_account_id: "acc_new", to_account_name: "示例备用账户",
      amount_cents: w(2000), day_of_month: 20, start_month: "2026-09", active: true, note: "",
      created_at: "2026-09-01T00:00:00Z", updated_at: "2026-09-01T00:00:00Z",
    },
    {
      id: "rpl_preview_03", name: "示例长钱定投", kind: "transfer",
      from_account_id: "acc_cash", from_account_name: "示例现金",
      to_account_id: "acc_fund_core", to_account_name: "示例组合C",
      amount_cents: w(1000), day_of_month: 20, start_month: "2026-10", active: true, note: "",
      created_at: "2026-10-01T00:00:00Z", updated_at: "2026-10-01T00:00:00Z",
    },
    {
      id: "rpl_preview_04", name: "示例海外长钱", kind: "transfer",
      from_account_id: "acc_cash", from_account_name: "示例现金",
      to_account_id: "acc_growth", to_account_name: "示例组合A",
      amount_cents: w(1000), day_of_month: 20, start_month: "2026-11", active: false, note: "暂停中",
      created_at: "2026-10-02T00:00:00Z", updated_at: "2026-10-02T00:00:00Z",
    },
  ];
  const recurringRuns = [
    {
      id: "rpr_preview_01", plan_id: "rpl_preview_01", plan_name: "示例公积金缴存", kind: "deposit",
      month: "2026-10", as_of: "2026-10-22", amount_cents: w(4250), status: "confirmed",
      snapshot_id: "snp_rpr_preview_01", created_at: "2026-10-22T02:00:00Z",
    },
    {
      id: "rpr_preview_02", plan_id: "rpl_preview_02", plan_name: "示例稳钱定投", kind: "transfer",
      month: "2026-10", as_of: "2026-10-20", amount_cents: w(2000), status: "confirmed",
      transfer_id: "trf_preview_01", created_at: "2026-10-20T02:00:00Z",
    },
    {
      id: "rpr_preview_03", plan_id: "rpl_preview_02", plan_name: "示例稳钱定投", kind: "transfer",
      month: "2026-09", as_of: "2026-09-20", amount_cents: w(2000), status: "skipped",
      reason: "账户「示例现金」已有更晚的已确认快照 2026-09-21（晚于周期日 2026-09-20）",
      created_at: "2026-09-25T02:00:00Z",
    },
    {
      id: "rpr_preview_04", plan_id: "rpl_preview_01", plan_name: "示例公积金缴存", kind: "deposit",
      month: "2026-09", as_of: "2026-09-22", amount_cents: w(4250), status: "undone",
      snapshot_id: "snp_rpr_preview_04", created_at: "2026-09-22T02:00:00Z",
    },
  ];
  function recurringPlanView(plan) {
    const runs = recurringRuns
      .filter((run) => run.plan_id === plan.id)
      .sort((a, b) => (a.month === b.month ? String(b.created_at).localeCompare(String(a.created_at)) : (a.month < b.month ? 1 : -1)));
    const latest = runs[0];
    return {
      ...plan,
      last_run_status: latest?.status || "",
      last_run_month: latest?.month || "",
      last_run_as_of: latest?.as_of || "",
    };
  }
  function recurringAccountName(id) {
    const item = [...accountTree.accounts, ...accountTree.portfolios].find((account) => account.id === id);
    return item?.name || "";
  }

  function holding(seq, code, name, quantity, nav, cents, navDate = "2026-10-17") {
    return {
      seq,
      fund_code: code,
      fund_name: name,
      fund_account: "F" + code,
      sales_org: "示例销售机构A",
      trade_account: "90000001",
      quantity,
      share_date: "2026-10-18",
      nav,
      nav_date: navDate,
      market_value_cents: cents,
      currency: "人民币",
      currency_code: "CNY",
      dividend_method: "红利再投资",
    };
  }

  const importAccounts = [
    { id: "fund_top", name: "示例基金账户", type: "fund", currency: "CNY", has_children: true, has_snapshots: false },
    { id: "fund_core", name: "示例组合C", type: "fund", currency: "CNY", parent_id: "fund_top", parent_name: "示例基金账户", has_children: false, has_snapshots: true },
    { id: "fund_pending", name: "示例组合D", type: "fund", currency: "CNY", parent_id: "fund_top", parent_name: "示例基金账户", has_children: false, has_snapshots: true },
    { id: "fund_done", name: "示例组合E", type: "fund", currency: "CNY", parent_id: "fund_top", parent_name: "示例基金账户", has_children: false, has_snapshots: true },
    { id: "fund_legacy", name: "示例旧基金账户", type: "fund", currency: "CNY", has_children: false, has_snapshots: true },
    { id: "fund_spare", name: "示例备用基金账户", type: "fund", currency: "CNY", has_children: false, has_snapshots: true },
    { id: "mixed_top", name: "示例混合账户", type: "mixed", currency: "CNY", has_children: false, has_snapshots: false },
  ];

  const previewGroups = [
    {
      sales_org: "示例销售机构A",
      trade_account: "90000001",
      name: "示例成员A",
      mode: "existing",
      account_id: "fund_core",
      account_name: "示例组合C",
      top_account_id: "fund_top",
      top_account_name: "示例基金账户",
      portfolio_id: "fund_core",
      portfolio_name: "示例组合C",
      direct: false,
      ignored: false,
      fund_count: 3,
      market_value_cents: w(68420.55),
      top_funds: ["虚构成长混合", "虚构宽基ETF", "虚构稳健债券"],
      holdings: [
        holding(1, "000001", "虚构成长混合", "28000.50", "1.2840", w(35952)),
        holding(2, "000002", "虚构宽基ETF", "14500.00", "1.2967", w(18802.15)),
        holding(3, "000003", "虚构稳健债券", "11400.00", "1.1988", w(13666.4)),
      ],
    },
    {
      sales_org: "示例销售机构B",
      trade_account: "90000002",
      name: "示例成员A",
      mode: "existing",
      account_id: "fund_spare",
      account_name: "示例备用基金账户",
      top_account_id: "fund_spare",
      top_account_name: "示例备用基金账户",
      direct: true,
      ignored: false,
      fund_count: 2,
      market_value_cents: w(15238),
      top_funds: ["虚构红利指数", "虚构货币基金"],
      holdings: [
        holding(4, "000004", "虚构红利指数", "9000.00", "1.0520", w(9468)),
        holding(5, "000005", "虚构货币基金", "5500.00", "1.0491", w(5770)),
      ],
    },
    {
      sales_org: "示例销售机构C",
      trade_account: "90000003",
      name: "示例成员B",
      mode: "existing",
      account_id: "fund_pending",
      account_name: "示例组合D",
      top_account_id: "fund_top",
      top_account_name: "示例基金账户",
      portfolio_id: "fund_pending",
      portfolio_name: "示例组合D",
      direct: false,
      ignored: false,
      fund_count: 2,
      market_value_cents: w(41206.66),
      top_funds: ["虚构价值混合", "虚构短债基金"],
      holdings: [
        holding(6, "000006", "虚构价值混合", "20000.00", "1.3512", w(27024)),
        holding(7, "000007", "虚构短债基金", "12000.00", "1.1804", w(14182.66)),
      ],
    },
    {
      sales_org: "示例销售机构D",
      trade_account: "90000004",
      name: "示例成员B",
      mode: "existing",
      account_id: "fund_done",
      account_name: "示例组合E",
      top_account_id: "fund_top",
      top_account_name: "示例基金账户",
      portfolio_id: "fund_done",
      portfolio_name: "示例组合E",
      direct: false,
      ignored: false,
      fund_count: 1,
      market_value_cents: w(22890),
      top_funds: ["虚构平衡基金"],
      holdings: [
        holding(8, "000008", "虚构平衡基金", "15000.00", "1.5260", w(22890)),
      ],
    },
    {
      sales_org: "示例销售机构E",
      trade_account: "90000005",
      name: "示例成员A",
      mode: "unmapped",
      ignored: false,
      issue: "未选择账户",
      fund_count: 1,
      market_value_cents: w(9876.54),
      top_funds: ["虚构远山混合"],
      holdings: [
        holding(9, "000009", "虚构远山混合", "7500.00", "1.3169", w(9876.54)),
      ],
    },
    {
      sales_org: "示例销售机构F",
      trade_account: "90000006",
      name: "示例成员A",
      mode: "ignore",
      ignored: true,
      fund_count: 1,
      market_value_cents: w(1234),
      top_funds: ["虚构测试基金"],
      holdings: [
        holding(10, "000010", "虚构测试基金", "1000.00", "1.2340", w(1234)),
      ],
    },
    {
      sales_org: "示例销售机构G",
      trade_account: "90000007",
      name: "示例成员A",
      mode: "existing",
      account_id: "fund_legacy",
      account_name: "示例旧基金账户",
      top_account_id: "fund_legacy",
      direct: true,
      ignored: false,
      fund_count: 1,
      market_value_cents: w(31500),
      top_funds: ["虚构旧平台混合"],
      holdings: [
        holding(11, "000011", "虚构旧平台混合", "21000.00", "1.5000", w(31500)),
      ],
    },
  ];

  const targets = [
    {
      key: "id:fund_core",
      account_id: "fund_core",
      account_name: "示例组合C",
      group_count: 1,
      fund_count: 3,
      market_value_cents: w(68420.55),
      previous_as_of: "2026-10-01",
      already_imported: false,
      diff: {
        ...emptyDiff,
        added: [{ name: "虚构稳健债券", code: "000003", quantity: "11400.00", market_value_cents: w(13666.4) }],
        value_changed: [{ name: "虚构成长混合", old_value_cents: w(34500), new_value_cents: w(35952), delta_value_cents: w(1452) }],
        total_before_cents: w(58000),
        total_after_cents: w(68420.55),
        total_delta_cents: w(10420.55),
      },
      anomalies: [],
      holdings: [
        { name: "虚构成长混合", code: "000001", quantity: "28000.50", market_value_cents: w(35952), note: "净值 1.2840" },
        { name: "虚构宽基ETF", code: "000002", quantity: "14500.00", market_value_cents: w(18802.15), note: "净值 1.2967" },
        { name: "虚构稳健债券", code: "000003", quantity: "11400.00", market_value_cents: w(13666.4), note: "净值 1.1988" },
      ],
    },
    {
      key: "id:fund_spare",
      account_id: "fund_spare",
      account_name: "示例备用基金账户",
      group_count: 1,
      fund_count: 2,
      market_value_cents: w(15238),
      previous_as_of: "2026-10-01",
      already_imported: false,
      diff: {
        ...emptyDiff,
        total_before_cents: w(11500),
        total_after_cents: w(15238),
        total_delta_cents: w(3738),
      },
      anomalies: [
        { code: "total_change", message: "账户总市值相对上次变化 32.4%，超过阈值 20%" },
      ],
      holdings: [
        { name: "虚构红利指数", code: "000004", quantity: "9000.00", market_value_cents: w(9468), note: "净值 1.0520" },
        { name: "虚构货币基金", code: "000005", quantity: "5500.00", market_value_cents: w(5770), note: "净值 1.0491" },
      ],
    },
    {
      key: "id:fund_pending",
      account_id: "fund_pending",
      account_name: "示例组合D",
      group_count: 1,
      fund_count: 2,
      market_value_cents: w(41206.66),
      previous_as_of: "2026-10-01",
      already_imported: true,
      imported_status: "efund_import / 待确认",
      existing_snapshot_id: "snap_pending_01",
      existing_snapshot_source: "efund_import",
      diff: {
        ...emptyDiff,
        total_before_cents: w(41206.66),
        total_after_cents: w(41206.66),
      },
      anomalies: [],
      holdings: [],
    },
    {
      key: "id:fund_done",
      account_id: "fund_done",
      account_name: "示例组合E",
      group_count: 1,
      fund_count: 1,
      market_value_cents: w(22890),
      previous_as_of: "2026-10-01",
      already_imported: true,
      imported_status: "efund_import / 已确认",
      existing_snapshot_id: "snap_done_01",
      existing_snapshot_source: "efund_import",
      diff: {
        ...emptyDiff,
        total_before_cents: w(22890),
        total_after_cents: w(22890),
      },
      anomalies: [],
      holdings: [],
    },
    {
      key: "id:fund_legacy",
      account_id: "fund_legacy",
      account_name: "示例旧基金账户",
      group_count: 1,
      fund_count: 1,
      market_value_cents: w(31500),
      previous_as_of: "2026-10-01",
      already_imported: true,
      imported_status: "mcp / 已确认",
      existing_snapshot_id: "snap_legacy_01",
      existing_snapshot_source: "mcp",
      diff: {
        ...emptyDiff,
        total_before_cents: w(31500),
        total_after_cents: w(31500),
      },
      anomalies: [],
      holdings: [],
    },
  ];

  const sumBy = (items, pick) => items.reduce((total, item) => total + pick(item), 0);
  const groupValue = (group) => sumBy(group.holdings, (holding) => holding.market_value_cents);
  const groupFundCount = (group) => new Set(group.holdings.map((holding) => holding.fund_code)).size;

  for (const group of previewGroups) {
    group.fund_count = groupFundCount(group);
    group.market_value_cents = groupValue(group);
  }
  for (const target of targets) {
    const groups = previewGroups.filter((group) => group.mode === "existing" && group.account_id === target.account_id);
    target.group_count = groups.length;
    target.fund_count = new Set(groups.flatMap((group) => group.holdings.map((holding) => holding.fund_code))).size;
    target.market_value_cents = sumBy(groups, groupValue);
  }

  function syncPreviewTotals(preview) {
    const blocking = preview.warnings.filter((warning) => warning.severity === "blocks_write");
    preview.file_total_cents = sumBy(preview.groups, groupValue);
    preview.ignored_total_cents = sumBy(preview.groups.filter((group) => group.ignored), groupValue);
    preview.unmapped_total_cents = sumBy(preview.groups.filter((group) => group.mode === "unmapped"), groupValue);
    preview.total_market_value_cents = sumBy(preview.targets, (target) => target.market_value_cents);
    preview.total_holding_count = sumBy(preview.targets, (target) => target.fund_count);
    if (blocking.length) {
      preview.can_import = false;
      preview.blocked_by_data = true;
      preview.block_reason = `文件校验未通过，禁止写入：${blocking.map((warning) => warning.message).join("；")}`;
    }
    return preview;
  }

  const preview = {
    token: "preview-token",
    file_name: "持有信息-2026-10-18.xlsx",
    meta: {
      share_date: "2026-10-18",
      print_time: "2026-10-18 20:16:42",
      total_records: sumBy(previewGroups, (group) => group.holdings.length),
      actual_rows: sumBy(previewGroups, (group) => group.holdings.length),
      records_match: true,
      nav_date_mismatch_funds: 1,
    },
    warnings: [
      { code: "nav_date_mismatch", severity: "info", message: "1 只 QDII 基金净值日期与份额日期不一致" },
      { code: "value_mismatch", severity: "warning", message: "示例销售机构A合计金额相差 0.01 元" },
    ],
    groups: previewGroups,
    targets,
    accounts: importAccounts,
    can_import: true,
    block_reason: "",
    blocked_by_data: false,
    total_market_value_cents: 0,
    file_total_cents: 0,
    ignored_total_cents: 0,
    unmapped_total_cents: 0,
    mapping_error: "",
    total_holding_count: 0,
  };
  syncPreviewTotals(preview);

  const donePreview = JSON.parse(JSON.stringify(preview));
  donePreview.groups[4] = {
    ...donePreview.groups[4],
    mode: "ignore",
    ignored: true,
    issue: "",
  };
  donePreview.targets = donePreview.targets.map((target) => ({
    ...target,
    already_imported: true,
    imported_status: target.account_id === "fund_legacy"
      ? "mcp / 已确认"
      : target.account_id === "fund_spare" || target.account_id === "fund_pending"
        ? "efund_import / 待确认"
        : "efund_import / 已确认",
  }));
  syncPreviewTotals(donePreview);
  donePreview.can_import = false;

  let importFinished = false;
  const undoneSnapshots = new Set();

  function currentPreview() {
    const base = importFinished ? donePreview : preview;
    if (!undoneSnapshots.size) return base;
    const copy = JSON.parse(JSON.stringify(base));
    copy.targets = copy.targets.map((target) => undoneSnapshots.has(target.existing_snapshot_id)
      ? { ...target, already_imported: false, imported_status: "", existing_snapshot_id: "", existing_snapshot_source: "" }
      : target);
    copy.can_import = true;
    copy.block_reason = "";
    return syncPreviewTotals(copy);
  }

  const importResult = {
    summary: "本次导入：1 组生效，1 组待确认，3 组之前已导入",
    applied: 1,
    pending: 1,
    skipped: 3,
    failed: 0,
    results: [
      { account_id: "fund_core", account_name: "示例组合C", status: "applied", snapshot_id: "snap_mock_01", market_value_cents: w(68420.55) },
      { account_id: "fund_spare", account_name: "示例备用基金账户", status: "pending", message: "进入待确认", anomalies: ["账户总市值相对上次变化 32.4%，超过阈值 20%"], market_value_cents: w(15238) },
      { account_id: "fund_pending", account_name: "示例组合D", status: "skipped", message: "之前已导入：该账户在 2026-10-18 已有 efund_import / 待确认 快照", existing_snapshot_id: "snap_pending_01", existing_snapshot_source: "efund_import", market_value_cents: w(41206.66) },
      { account_id: "fund_done", account_name: "示例组合E", status: "skipped", message: "之前已导入：该账户在 2026-10-18 已有 efund_import / 已确认 快照", existing_snapshot_id: "snap_done_01", existing_snapshot_source: "efund_import", market_value_cents: w(22890) },
      { account_id: "fund_legacy", account_name: "示例旧基金账户", status: "skipped", message: "之前已导入：该账户在 2026-10-18 已有 mcp / 已确认 快照", existing_snapshot_id: "snap_legacy_01", existing_snapshot_source: "mcp", market_value_cents: w(31500) },
    ],
  };

  function mockUnits(text) {
    const value = Number(text);
    return Number.isFinite(value) ? value : 0;
  }
  function mockFormatUnits(value) {
    return String(Math.round(value * 100) / 100);
  }
  const mockCategoryNames = {
    1: "现金", 2: "A 股", 3: "境内债券", 4: "海外新兴市场股票",
    5: "海外债券", 6: "海外成熟市场股票", 7: "原油", 8: "黄金",
  };
  function recomputeIndexGroups(plan) {
    const buckets = new Map();
    const ensure = name => {
      if (!buckets.has(name)) {
        buckets.set(name, {
          index_name: name, target: 0, my: 0, external: 0, total: 0, gap: 0,
          market_value_cents: 0,
        });
      }
      return buckets.get(name);
    };
    for (const item of plan.items || []) {
      const bucket = ensure(String(item.index_name ?? "").trim());
      const target = mockUnits(item.target_units);
      const my = mockUnits(item.my_units);
      const external = mockUnits(item.external_units);
      bucket.target += target;
      bucket.my += my;
      bucket.external += external;
      bucket.total += my + external;
      bucket.gap += target - (my + external);
      bucket.market_value_cents += Number(item.market_value_cents) || 0;
    }
    ensure("");
    const groups = [...buckets.values()].map(bucket => ({
      index_name: bucket.index_name,
      target_units: mockFormatUnits(bucket.target),
      my_units: mockFormatUnits(bucket.my),
      external_units: mockFormatUnits(bucket.external),
      total_units: mockFormatUnits(bucket.total),
      gap_units: mockFormatUnits(bucket.gap),
      market_value_cents: bucket.market_value_cents,
      ...(plan.base_units != null && bucket.target !== 0
        ? { percent: (bucket.total / bucket.target) * 100 }
        : {}),
    }));
    groups.sort((a, b) => {
      if ((a.index_name === "") !== (b.index_name === "")) return a.index_name === "" ? 1 : -1;
      const targetDiff = mockUnits(b.target_units) - mockUnits(a.target_units);
      if (targetDiff) return targetDiff;
      const totalDiff = mockUnits(b.total_units) - mockUnits(a.total_units);
      if (totalDiff) return totalDiff;
      return a.index_name < b.index_name ? -1 : a.index_name > b.index_name ? 1 : 0;
    });
    plan.index_groups = groups;
    return plan;
  }
  const planProgress = [
    {
      account_id: "acc_fund_core", name: "示例组合C · 长赢-150", base_units: "150", unit_cents: w(1000),
      created_at: "2026-10-01T00:00:00Z", updated_at: "2026-10-01T00:00:00Z",
      target_units: "93", my_units: "51", external_units: "11", total_units: "62",
      gap_units: "31", percent: 66.67,
      items: [
        {
          code: "022424", name: "广发中证A500ETF联接A", category: 2, category_name: "A 股", index_name: "中证A500",
          target_units: "5", in_snapshot: true,
          my_units: "5", my_units_note: "", my_units_updated_at: "2026-10-17T23:04:00Z",
          external_units: "0", total_units: "5", gap_units: "0", percent: 100,
          quantity: "3642.42", market_value_cents: w(3769.54),
          external: [],
        },
        {
          code: "001180", name: "广发医药卫生联接A", category: 2, category_name: "A 股", index_name: "中证全指医药卫生",
          target_units: "5", in_snapshot: true,
          my_units: "3", my_units_note: "", my_units_updated_at: "2026-10-17T22:48:00Z",
          external_units: "1", total_units: "4", gap_units: "1", percent: 80,
          quantity: "2928.39", market_value_cents: w(2329.53),
          external: [
            { account_id: "acc_xueqiu", account_name: "虚构雪球账户", code: "001180", plan_code: "001180",
              name: "广发医药卫生联接A", as_of: "2026-10-18", market_value_cents: w(1020), cost_cents: w(980),
              units: "1", linked_total_units: "1", suggested_units: "0.98", suggested_basis: "cost" },
          ],
        },
        {
          code: "100032", name: "富国中证红利指数增强A", category: 2, category_name: "A 股", index_name: "中证红利",
          target_units: "5", in_snapshot: false,
          my_units: "0", external_units: "0", total_units: "0", gap_units: "5", percent: 0,
          external: [],
        },
        {
          code: "012323", name: "华宝医疗ETF联接C", category: 2, category_name: "A 股", index_name: "中证医疗",
          target_units: "4", in_snapshot: true,
          my_units: "1", my_units_note: "", my_units_updated_at: "2026-10-17T22:49:00Z",
          external_units: "3", total_units: "4", gap_units: "0", percent: 100,
          quantity: "1606.94", market_value_cents: w(937.01),
          external: [
            { account_id: "acc_xueqiu", account_name: "虚构雪球账户", code: "012323", plan_code: "012323",
              name: "华宝医疗ETF联接C", as_of: "2026-10-18", market_value_cents: w(2100), cost_cents: w(2000),
              units: "2", linked_total_units: "2", suggested_units: "2", suggested_basis: "cost" },
            { account_id: "acc_alipay", account_name: "虚构支付宝账户", code: "012323", plan_code: "012323",
              name: "华宝医疗ETF联接C", as_of: "2026-10-18", market_value_cents: w(980), units: "1",
              linked_total_units: "1", suggested_units: "0.98", suggested_basis: "market_value" },
          ],
        },
        {
          code: "021550", name: "博时中证红利低波100联接A", category: 2, category_name: "A 股", index_name: "中证红利低波动100",
          target_units: "4", in_snapshot: true,
          my_units: "4", my_units_note: "", my_units_updated_at: "2026-10-17T22:48:00Z",
          external_units: "0", total_units: "4", gap_units: "0", percent: 100,
          quantity: "3740.12", market_value_cents: w(4303.01),
          external: [],
        },
        {
          code: "162412", name: "华宝医疗ETF联接A", category: 2, category_name: "A 股", index_name: "中证医疗",
          target_units: "4", in_snapshot: true,
          my_units: "1", my_units_note: "", my_units_updated_at: "2026-10-17T22:49:00Z",
          external_units: "3", total_units: "4", gap_units: "0", percent: 100,
          quantity: "1765.6", market_value_cents: w(1040.82),
          external: [
            { account_id: "acc_alipay", account_name: "虚构支付宝账户", code: "162412", plan_code: "162412",
              name: "华宝医疗ETF联接A", as_of: "2026-10-18", market_value_cents: w(3100), units: "3",
              linked_total_units: "3", suggested_units: "3.1", suggested_basis: "market_value" },
          ],
        },
        {
          code: "020602", name: "易方达中证红利低波动联接A", category: 2, category_name: "A 股", index_name: "中证红利低波动",
          target_units: "3", in_snapshot: true,
          my_units: "3", my_units_note: "", my_units_updated_at: "2026-10-17T22:48:00Z",
          external_units: "0", total_units: "3", gap_units: "0", percent: 100,
          quantity: "2919.47", market_value_cents: w(3254.04),
          external: [],
        },
        {
          code: "000003", name: "虚构稳健债券", category: 3, category_name: "境内债券", index_name: "中债1-3年国开债",
          target_units: "10", in_snapshot: true,
          my_units: "2.5", my_units_note: "8 月对账", my_units_updated_at: "2026-10-16T08:00:00Z",
          external_units: "0", total_units: "2.5", gap_units: "7.5", percent: 25,
          quantity: "68000", market_value_cents: w(820933.5), external: [],
        },
        {
          code: "012348", name: "虚构恒生科技", category: 6, category_name: "海外成熟市场股票", index_name: "恒生科技",
          target_units: "6", in_snapshot: true,
          my_units: "1.2", external_units: "0", total_units: "1.2", gap_units: "4.8", percent: 20,
          quantity: "4200", market_value_cents: w(38200), external: [],
        },
        {
          code: "000002", name: "虚构消费", category: 0, category_name: "未分类", index_name: "中证医疗",
          target_units: "12", in_snapshot: true,
          my_units: "3", my_units_note: "8 月对账", my_units_updated_at: "2026-10-17T09:00:00Z",
          external_units: "0", total_units: "3", gap_units: "9", percent: 25,
          quantity: "12000", market_value_cents: w(120000), external: [],
        },
      ],
    },
    {
      account_id: "acc_dividend", name: "示例组合B · 长赢-S", base_units: null, unit_cents: w(1000),
      created_at: "2026-10-02T00:00:00Z", updated_at: "2026-10-02T00:00:00Z",
      target_units: "9", my_units: "3.5", external_units: "0.55", total_units: "4.05",
      gap_units: "4.95",
      items: [{
        code: "510002", name: "虚构红利ETF", category: 6, category_name: "海外成熟市场股票", index_name: "中证红利",
        target_units: "2", in_snapshot: true,
        my_units: "1.5", external_units: "0.55", total_units: "2.05", gap_units: "-0.05",
        quantity: "188000", market_value_cents: w(612340.6),
        external: [{
          account_id: "acc_alipay", account_name: "虚构支付宝账户", code: "000002", plan_code: "510002",
          name: "虚构消费", as_of: "2026-10-18", market_value_cents: w(2200), units: "0.3",
          linked_total_units: "0.3", suggested_units: "2.2", suggested_basis: "market_value",
        }, {
          account_id: "acc_xueqiu", account_name: "虚构雪球账户", code: "000001", plan_code: "510002",
          name: "虚构成长混合", as_of: "2026-10-18", market_value_cents: w(4800), cost_cents: w(3900),
          units: "0.25", linked_total_units: "3.5", suggested_units: "3.9", suggested_basis: "cost",
        }],
      }, {
        code: "000051", name: "虚构沪深300", category: 2, category_name: "A 股", index_name: "沪深300",
        target_units: "6", in_snapshot: true,
        my_units: "2", external_units: "0", total_units: "2", gap_units: "4",
        quantity: "10000", market_value_cents: w(40000), external: [],
      }, {
        code: "000999", name: "虚构未记录份数", category: 3, category_name: "境内债券",
        index_name: "中债1-3年国开债",
        target_units: "1", in_snapshot: false,
        my_units: null, external_units: "0", total_units: "0", gap_units: "1",
        market_value_cents: 0, external: [],
      }],
    },
  ];
  // 指数看板按后端同一规则组装：只取计划映射里的指数，行情缺失的照样列出，
  // 按 3 年 PE 百分位从低到高、没有百分位的排最后、再按名称。
  const quoteStamp = { as_of: "2026-10-18", source: "妙想（东方财富）", fetched_at: "2026-10-18T08:30:00Z" };
  const indexQuotes = [
    { index_name: "沪深300", ...quoteStamp, close: 4012.34, change_pct: 0.62,
      pe_ttm: 12.6, pb: 1.35, pe_percentile_3y: 48.2 },
    { index_name: "中证红利", ...quoteStamp, close: 5123.4, change_pct: -0.17,
      pe_ttm: 7.4, pb: 0.82, pe_percentile_3y: 12.9 },
    { index_name: "中证医疗", ...quoteStamp, close: 8123.4, change_pct: -1.24,
      pe_ttm: 31.8, pb: 3.1, pe_percentile_3y: 8.6 },
    { index_name: "中债1-3年国开债", ...quoteStamp, close: 101.24, change_pct: 0.03 },
    { index_name: "中证海外中国互联网50", ...quoteStamp, close: 5604.69, change_pct: -1.34,
      pe_ttm: 13.29, pb: 1.62, pe_percentile_3y: 1.5 },
    { index_name: "中证海外中国互联网", ...quoteStamp, close: 3758.75, change_pct: 0.45,
      pe_ttm: 15.24, pb: 1.7, pe_percentile_3y: 3.2 },
    { index_name: "恒生指数", ...quoteStamp, close: 22126.36, change_pct: -0.92,
      pe_ttm: 9.79, pb: 1.04, pe_percentile_3y: 37.5 },
    { index_name: "恒生科技", ...quoteStamp, close: 3596.52, change_pct: -1.0,
      pe_ttm: 17.1, pb: 1.99, pe_percentile_3y: 5.1 },
    { index_name: "中证A500", ...quoteStamp, close: 4817.42, change_pct: -0.05,
      pe_ttm: 15.52, pb: 1.51, pe_percentile_3y: 49.2 },
    { index_name: "中证养老产业", ...quoteStamp, close: 5563.16, change_pct: -0.93,
      pe_ttm: 16.34, pb: 1.76, pe_percentile_3y: 70.6 },
    { index_name: "中证红利低波动100", ...quoteStamp, close: 12159.96, change_pct: 0.04,
      pe_ttm: 9.89, pb: 0.87, pe_percentile_3y: 90.7 },
    { index_name: "中证红利低波动", ...quoteStamp, close: 11375.57, change_pct: -0.15,
      pe_ttm: 8.96, pb: 0.85, pe_percentile_3y: 84.0 },
    { index_name: "中证500", ...quoteStamp, close: 6556.75, change_pct: 0.53,
      pe_ttm: 26.18, pb: 1.91, pe_percentile_3y: 30.4 },
    { index_name: "上证50", ...quoteStamp, close: 2777.92, change_pct: -0.64,
      pe_ttm: 11.86, pb: 1.27, pe_percentile_3y: 90.5 },
    { index_name: "中证主要消费", ...quoteStamp, close: 13931.9, change_pct: -0.84,
      pe_ttm: 29.35, pb: 3.94, pe_percentile_3y: 99.6 },
    { index_name: "中债7-10年国开债", ...quoteStamp, close: 118.42, change_pct: 0.08 },
    { index_name: "标普500", ...quoteStamp, close: 6984.58, change_pct: -1.15,
      pe_ttm: 22.29, pb: 4.95 },
    { index_name: "标普全球1200医疗保健", ...quoteStamp, close: 1642.8, change_pct: 0.21 },
    { index_name: "纳斯达克100", ...quoteStamp, close: 25951.63, change_pct: -1.37,
      pe_ttm: 25.86, pb: 7.97 },
  ];
  // 预置指数代码；没有映射的指数（中债、原油、黄金等）不显示代码。
  const indexCodes = {
    "沪深300": "000300", "中证500": "000905", "上证50": "000016", "中证A500": "000510",
    "中证主要消费": "000932", "中证红利": "000922", "中证红利低波动": "H30269",
    "中证红利低波动100": "930955", "中证医疗": "399989", "中证全指医药卫生": "000991",
    "中证养老产业": "399812", "中证海外中国互联网50": "H30533", "中证海外中国互联网": "H11137",
    "恒生指数": "HSI", "恒生科技": "HSTECH", "纳斯达克100": "NDX", "标普500": "SPX",
  };
  // 只给指数页补的持仓形态：两个计划各带目标与持有、目标为 0 只有持有、整行无行情。
  const indexOnlyRows = [
    {
      index_name: "中证海外中国互联网50", target_units: "8", total_units: "8",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "4", total_units: "4" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "4", total_units: "4" },
      ],
    },
    {
      index_name: "中证海外中国互联网", target_units: "11", total_units: "10",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "4", total_units: "4" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "7", total_units: "6" },
      ],
    },
    {
      index_name: "恒生指数", target_units: "10", total_units: "0",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "7", total_units: "0" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "3", total_units: "0" },
      ],
    },
    {
      index_name: "恒生科技", target_units: "5", total_units: "5",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "3", total_units: "3" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "2", total_units: "2" },
      ],
    },
    {
      index_name: "中证A500", target_units: "10", total_units: "9",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "5", total_units: "4" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "5", total_units: "5" },
      ],
    },
    {
      index_name: "中证养老产业", target_units: "10", total_units: "1.8",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "7", total_units: "0.8" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "3", total_units: "1" },
      ],
    },
    {
      index_name: "中债1-3年国开债", target_units: "10", total_units: "8",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "5", total_units: "4" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "5", total_units: "4" },
      ],
    },
    {
      index_name: "中证红利低波动100", target_units: "8", total_units: "8",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "4", total_units: "4" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "4", total_units: "4" },
      ],
    },
    {
      index_name: "中证红利低波动", target_units: "6", total_units: "6",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "3", total_units: "3" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "3", total_units: "3" },
      ],
    },
    {
      index_name: "中证500", target_units: "5", total_units: "0",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "4", total_units: "0" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "1", total_units: "0" },
      ],
    },
    {
      index_name: "标普全球1200医疗保健", target_units: "4", total_units: "1",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "2", total_units: "1" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "2", total_units: "0" },
      ],
    },
    {
      index_name: "上证50", target_units: "3", total_units: "0",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "2", total_units: "0" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "1", total_units: "0" },
      ],
    },
    {
      index_name: "中证主要消费", target_units: "2", total_units: "2",
      holdings: [
        { plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "1", total_units: "1" },
        { plan_account_id: "acc_dividend", plan_name: "长赢-S", target_units: "1", total_units: "1" },
      ],
    },
    {
      index_name: "中债7-10年国开债", target_units: "2", total_units: "0",
      holdings: [{ plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "2", total_units: "0" }],
    },
    {
      index_name: "标普500", target_units: "1", total_units: "0",
      holdings: [{ plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "1", total_units: "0" }],
    },
    {
      index_name: "纳斯达克100", target_units: "1", total_units: "0",
      holdings: [{ plan_account_id: "acc_fund_core", plan_name: "长赢-150", target_units: "1", total_units: "0" }],
    },
  ];
  // 假历史日线汇总：覆盖满 5 年、不足 5 年、低点区域和无历史四种展示。
  const indexHistoryStats = {
    "沪深300": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 4012.34, high_5y: 4917.2, low_5y: 3270.5,
      drawdown_pct: -18.4, range_position_pct: 45.1, from_low_pct: 22.68, near_low: false,
    },
    "中证红利": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 5123.4, high_5y: 5580.1, low_5y: 4800,
      drawdown_pct: -8.19, range_position_pct: 41.4, from_low_pct: 6.74, near_low: true,
    },
    "中证医疗": {
      history_from: "2024-06-03", history_to: "2026-10-18", points: 580, full_5y: false,
      coverage_years: 2.38, current: 8123.4, high_5y: 14120.5, low_5y: 7050,
      drawdown_pct: -42.47, range_position_pct: 15.19, from_low_pct: 15.23, near_low: false,
    },
    "中证海外中国互联网50": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 5604.69, high_5y: 11320.4, low_5y: 4372.9,
      drawdown_pct: -50.52, range_position_pct: 17.7, from_low_pct: 28.16, near_low: false,
    },
    "中证海外中国互联网": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 3758.75, high_5y: 7604.2, low_5y: 2842.6,
      drawdown_pct: -45.24, range_position_pct: 22.8, from_low_pct: 32.25, near_low: false,
    },
    "恒生指数": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 22126.36, high_5y: 27971.4, low_5y: 14687.2,
      drawdown_pct: -20.89, range_position_pct: 56.0, from_low_pct: 50.65, near_low: false,
    },
    "恒生科技": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 3596.52, high_5y: 6682.1, low_5y: 2801.9,
      drawdown_pct: -46.18, range_position_pct: 20.5, from_low_pct: 28.36, near_low: false,
    },
    "中证A500": {
      history_from: "2024-09-30", history_to: "2026-10-18", points: 496, full_5y: false,
      coverage_years: 2.05, current: 4817.42, high_5y: 6368.2, low_5y: 3663.4,
      drawdown_pct: -24.42, range_position_pct: 42.6, from_low_pct: 31.5, near_low: false,
    },
    "中证养老产业": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 5563.16, high_5y: 8290.7, low_5y: 4719.8,
      drawdown_pct: -32.89, range_position_pct: 23.6, from_low_pct: 17.87, near_low: false,
    },
    "中证红利低波动100": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 12159.96, high_5y: 12473.1, low_5y: 9006.5,
      drawdown_pct: -2.59, range_position_pct: 90.7, from_low_pct: 35.01, near_low: false,
    },
    "中证红利低波动": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 11375.57, high_5y: 11946.8, low_5y: 8378.5,
      drawdown_pct: -4.78, range_position_pct: 84.0, from_low_pct: 35.77, near_low: false,
    },
    "中证500": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 6556.75, high_5y: 9031.4, low_5y: 4450.9,
      drawdown_pct: -27.4, range_position_pct: 46.0, from_low_pct: 47.31, near_low: false,
    },
    "上证50": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 2777.92, high_5y: 3330.6, low_5y: 2199.3,
      drawdown_pct: -16.6, range_position_pct: 51.1, from_low_pct: 26.31, near_low: false,
    },
    "中证主要消费": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 13931.9, high_5y: 25991.2, low_5y: 11451.1,
      drawdown_pct: -46.39, range_position_pct: 17.1, from_low_pct: 21.66, near_low: false,
    },
    "标普500": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 6984.58, high_5y: 7816.3, low_5y: 3577.0,
      drawdown_pct: -10.67, range_position_pct: 80.3, from_low_pct: 95.26, near_low: false,
    },
    "纳斯达克100": {
      history_from: "2021-10-18", history_to: "2026-10-18", points: 1215, full_5y: true,
      coverage_years: 5, current: 25951.63, high_5y: 31216.8, low_5y: 10679.3,
      drawdown_pct: -16.89, range_position_pct: 74.3, from_low_pct: 143.01, near_low: false,
    },
  };
  function indexBoard({ history = true } = {}) {
    const buckets = new Map();
    for (const plan of planProgress) {
      for (const group of plan.index_groups || []) {
        const name = String(group.index_name || "").trim();
        if (!name) continue;
        if (!buckets.has(name)) {
          buckets.set(name, {
            index_name: name, target_units: "0", my_units: "0", external_units: "0",
            total_units: "0", market_value_cents: 0, holdings: [],
          });
        }
        const row = buckets.get(name);
        row.target_units = mockFormatUnits(mockUnits(row.target_units) + mockUnits(group.target_units));
        row.my_units = mockFormatUnits(mockUnits(row.my_units) + mockUnits(group.my_units));
        row.external_units = mockFormatUnits(mockUnits(row.external_units) + mockUnits(group.external_units));
        row.total_units = mockFormatUnits(mockUnits(row.my_units) + mockUnits(row.external_units));
        row.market_value_cents += Number(group.market_value_cents) || 0;
        // 真实数据里计划名是「长赢-150」这样的短名，示例计划名带「示例组合C ·」前缀，
        // 这里按同一规则取后半段，截图才和真实页面一致。
        row.holdings.push({
          plan_account_id: plan.account_id, plan_name: String(plan.name).split("·").pop().trim(),
          target_units: group.target_units, my_units: group.my_units,
          external_units: group.external_units, total_units: group.total_units,
        });
      }
    }
    // 指数页额外补几行，只为展示真实数据形态（多计划、目标 0、整行无行情）；
    // 这些行不写回 planProgress，长赢页数据不受影响。
    for (const extra of indexOnlyRows) {
      const existing = buckets.get(extra.index_name);
      if (existing) {
        Object.assign(existing, extra);
        continue;
      }
      buckets.set(extra.index_name, {
        my_units: extra.total_units, external_units: "0", market_value_cents: 0, ...extra,
      });
    }
    const quotes = new Map(indexQuotes.map(quote => [quote.index_name, quote]));
    const rows = [...buckets.values()].map(row => ({
      ...row,
      ...(indexCodes[row.index_name] ? { index_code: indexCodes[row.index_name] } : {}),
      quote: quotes.get(row.index_name) || null,
      ...(history && indexHistoryStats[row.index_name] ? { history_stats: indexHistoryStats[row.index_name] } : {}),
    }));
    const percentile = row => (row.quote && Number.isFinite(row.quote.pe_percentile_3y)
      ? row.quote.pe_percentile_3y : null);
    rows.sort((a, b) => {
      const pa = percentile(a);
      const pb = percentile(b);
      if ((pa == null) !== (pb == null)) return pa == null ? 1 : -1;
      if (pa != null && pa !== pb) return pa - pb;
      return a.index_name < b.index_name ? -1 : a.index_name > b.index_name ? 1 : 0;
    });
    const asOf = indexQuotes.reduce((latest, quote) => (quote.as_of > latest ? quote.as_of : latest), "");
    // 未设指数的品种不在上表，但计入长赢份数页合计，单独对账。
    const unindexed = {
      item_count: 6,
      target_units: "85", my_units: "27", external_units: "4", total_units: "31",
      market_value_cents: w(31000),
      plans: [
        {
          plan_account_id: "acc_fund_core", plan_name: "长赢-150", item_count: 3,
          target_units: "61", my_units: "12", external_units: "2", total_units: "14",
          market_value_cents: w(14000),
        },
        {
          plan_account_id: "acc_dividend", plan_name: "长赢-S", item_count: 3,
          target_units: "24", my_units: "15", external_units: "2", total_units: "17",
          market_value_cents: w(17000),
        },
      ],
    };
    return { as_of: asOf, sources: ["妙想（东方财富）"], rows, unindexed };
  }
  for (const plan of planProgress) recomputeIndexGroups(plan);
  const planCandidates = [
    { account_id: "acc_xueqiu", account_name: "虚构雪球账户", code: "001180", name: "广发医药卫生联接A",
      as_of: "2026-10-18", market_value_cents: w(1020), cost_cents: w(980), linked_units: "1",
      links: [{ plan_account_id: "acc_fund_core", plan_name: "示例组合C · 长赢-150", plan_code: "001180",
        item_name: "广发医药卫生联接A", units: "1" }] },
    { account_id: "acc_xueqiu", account_name: "虚构雪球账户", code: "012323", name: "华宝医疗ETF联接C",
      as_of: "2026-10-18", market_value_cents: w(2100), cost_cents: w(2000), linked_units: "2",
      links: [{ plan_account_id: "acc_fund_core", plan_name: "示例组合C · 长赢-150", plan_code: "012323",
        item_name: "华宝医疗ETF联接C", units: "2" }] },
    { account_id: "acc_alipay", account_name: "虚构支付宝账户", code: "012323", name: "华宝医疗ETF联接C",
      as_of: "2026-10-18", market_value_cents: w(980), linked_units: "1",
      links: [{ plan_account_id: "acc_fund_core", plan_name: "示例组合C · 长赢-150", plan_code: "012323",
        item_name: "华宝医疗ETF联接C", units: "1" }] },
    { account_id: "acc_alipay", account_name: "虚构支付宝账户", code: "162412", name: "华宝医疗ETF联接A",
      as_of: "2026-10-18", market_value_cents: w(3100), linked_units: "3",
      links: [{ plan_account_id: "acc_fund_core", plan_name: "示例组合C · 长赢-150", plan_code: "162412",
        item_name: "华宝医疗ETF联接A", units: "3" }] },
    { account_id: "acc_alipay", account_name: "虚构支付宝账户", code: "000002", name: "虚构消费",
      as_of: "2026-10-18", market_value_cents: w(2200), linked_units: "0.3",
      links: [{ plan_account_id: "acc_dividend", plan_name: "示例组合B · 长赢-S", plan_code: "510002",
        item_name: "虚构红利ETF", units: "0.3" }] },
    { account_id: "acc_xueqiu", account_name: "虚构雪球账户", code: "510002", name: "虚构红利ETF",
      as_of: "2026-10-18", market_value_cents: w(1000), linked_units: "0" },
  ];

  let mcpAutoStart = true;
  const grants = [
    { id: "grt_preview_claude", label: "示例 Claude Code", client_kind: "claude_code",
      client_name: "claude-code", client_version: "2.0.0", created_at: "2026-10-01T08:00:00Z",
      last_seen_at: "2026-10-18T09:00:00Z", revoked_at: null },
    { id: "grt_preview_codex", label: "示例 Codex", client_kind: "codex",
      client_name: "codex", client_version: "0.50.0", created_at: "2026-10-02T08:00:00Z",
      last_seen_at: null, revoked_at: null },
  ];
  const backupDirectory = "/Users/example/Library/Application Support/MioMoney/backups";
  let backupFiles = Array.from({ length: 12 }, (_, index) => {
    const day = 18 - index;
    const stamp = `202610${String(day).padStart(2, "0")}-030000`;
    const name = index === 7 ? `mio-backup-${stamp}.db` : `mio-${stamp}.db`;
    const size = Math.round((2.1 + (index % 4) * 0.25) * 1024 * 1024);
    return {
      path: `${backupDirectory}/${name}`,
      name,
      size_bytes: size,
      modified_at: new Date(2026, 9, day, 3, 0, 0).toISOString(),
    };
  });
  const articles = [
    { title: "纸舟实验", path: "ideas/card.md", status: "inbox", words: 12 },
    { title: "纸桥的跨度", path: "writing/topics/bridge.md", status: "topics", words: 28 },
    { title: "折纸风车", path: "writing/drafts/windmill.md", status: "drafts", words: 17 },
    { title: "小船下水", path: "writing/published/boat.md", status: "published", words: 32 },
  ];
  const articleBodies = new Map(articles.map(entry => [entry.path, "# " + entry.title + "\n\n这是一篇用于预览的虚构手记。"]));
  const examplePath = articles[2].path;
  const contentChanges = [
    { id: "note-1", kind: "update", path: examplePath, status: "pending", reason: "补上纸翼的折法", created_at: "2026-12-03T01:00:00Z" },
    { id: "note-2", kind: "update", path: articles[1].path, status: "expired", reason: "补充跨度测量", created_at: "2026-12-03T01:10:00Z" },
  ];
  const exampleDiff = { before: "# 折纸风车\n先折纸翼。", after: "# 折纸风车\n沿中线对折纸翼，再展开。"};
  let modules = { assets: true, content: params.get("content") !== "off", root: "~/Documents/vault",
    mappings: articles.map(({ path, status }) => ({ path: path.slice(0, path.lastIndexOf("/")), status })) };
  function boardCard(entry) {
    const source = modules.mappings.filter(m => entry.path === m.path || entry.path.startsWith(m.path + "/"))
      .sort((a, b) => b.path.length - a.path.length)[0];
    const parent = path => path.slice(0, path.lastIndexOf("/") + 1);
    const targets = {};
    for (const [status, label] of [["topics", "选题"], ["drafts", "草稿"], ["published", "已发"]]) {
      if (status === entry.status) continue;
      const dirs = modules.mappings.filter(m => m.status === status && source && parent(m.path) === parent(source.path) && !m.path.endsWith(".md"));
      targets[status] = dirs.length === 1 && parent(source.path) && entry.path !== source.path
        ? { path: dirs[0].path + entry.path.slice(source.path.length) }
        : { reason: "请为这个平台配置一个" + label + "目录" };
    }
    return { ...entry, targets, revision: { hash: articleBodies.get(entry.path), modified: "fixture", vault: modules.root } };
  }

  globalThis.wails = {
    Call: {
      async ByName(rawName, ...args) {
        const name = rawName.replace(/^main\./, "");
        switch (name) {
          case "ContentService.Settings": return modules;
          case "ContentService.SaveSettings": modules = args[0]; return;
          case "ContentService.ChooseRoot": return "~/Documents/vault";
          case "ContentService.CheckRoot": return;
          case "ContentService.List": return articles;
          case "ContentService.Board": return articles.filter(entry => entry.status !== "inbox").map(boardCard);
          case "ContentService.Move": {
            const [name, status, dest, revision] = args;
            if (!modules.content) throw new Error("内容模块已关闭");
            const item = articles.find(entry => entry.path === name);
            if (!item) throw new Error("文件已移动或删除，请刷新看板");
            const card = boardCard(item);
            if (dest !== card.targets[status]?.path || !dest) throw new Error("目录映射变了，请刷新看板");
            if (revision.hash !== card.revision.hash || revision.vault !== modules.root) throw new Error("文件已在别处被修改，请刷新看板");
            if (articleBodies.has(dest)) throw new Error("目标文件夹已有同名文件");
            articleBodies.set(dest, articleBodies.get(name));
            articleBodies.delete(name);
            item.path = dest;
            item.status = status;
            return dest;
          }
          case "ContentService.Read": {
            const item = articles.find(entry => entry.path === args[0]);
            return { ...item, body: articleBodies.get(item.path) };
          }
          case "ContentService.OpenEdit": return { body: articleBodies.get(args[0]), hash: "preview", modified: "fixture", vault: "fixture" };
          case "ContentService.Save": {
            if (page === "edit-conflict") throw new Error("文件已在别处被修改，未覆盖");
            articleBodies.set(args[0], args[1]);
            const item = articles.find(entry => entry.path === args[0]);
            item.title = args[1].match(/^# (.+)/m)?.[1] || item.title;
            item.words = args[1].trim().length;
            return;
          }
          case "ContentService.Directories":
            return modules.mappings.filter(m => m.status === args[0]).map(m => m.path);
          case "ContentService.Create": {
            const { dir, title, body, status } = args[0];
            const path = dir + "/fixture-" + (articles.length + 1) + ".md";
            articles.push({ title, path, status, words: body.length });
            articleBodies.set(path, status === "inbox" ? body : "# " + title + "\n\n" + body);
            return path;
          }
          case "ContentService.Pending": return contentChanges;
          case "ContentService.Diff": return exampleDiff;
          case "ContentService.Confirm":
          case "ContentService.Reject": {
            const index = contentChanges.findIndex(row => row.id === args[0]);
            if (index < 0) throw new Error("提议已处理");
            if (name.endsWith(".Confirm")) articleBodies.set(contentChanges[index].path, exampleDiff.after);
            contentChanges.splice(index, 1);
            return;
          }
          case "DataService.ListBackups":
            return {
              directory: backupDirectory,
              backups: backupFiles,
              total_bytes: backupFiles.reduce((sum, file) => sum + file.size_bytes, 0),
              keep: 10,
            };
          case "DataService.DeleteBackup": {
            const file = backupFiles.find(item => item.path === args[0]);
            backupFiles = backupFiles.filter(item => item.path !== args[0]);
            return { freed_bytes: file?.size_bytes || 0 };
          }
          case "DataService.PruneBackups": {
            const removed = backupFiles.slice(10);
            backupFiles = backupFiles.slice(0, 10);
            return { deleted: removed.length, freed_bytes: removed.reduce((sum, file) => sum + file.size_bytes, 0) };
          }
          case "DataService.InspectBackup":
            return { path: args[0], schema_version: 27, will_migrate: false };
          case "DataService.RequestRestore":
            return { source: args[0], requested_at: new Date().toISOString(), will_migrate: false };
          case "DataService.QuitForRestore":
            return null;
          case "DataService.TakeRestoreResult":
            return null;
          case "DataService.ChooseBackupDestination":
            return `${backupDirectory}/mio-20261018-120000.db`;
          case "DataService.BackupTo":
            return { path: args[0], size_bytes: 2 * 1024 * 1024 };
          case "DataService.ChooseBackupSource":
            return `${backupDirectory}/mio-20261018-030000.db`;
          case "DataService.ChooseExportDestination":
            return "/Users/example/Downloads/mio-export-20261018-120000.json";
          case "DataService.ExportTo":
            return { path: args[0], size_bytes: 64 * 1024 };
          case "PreferencesService.Get": return prefs;
          case "PreferencesService.AccountLayout":
            return JSON.parse(localStorage.getItem("mio-preview-layout") || '{"mode":"manual"}');
          case "PreferencesService.UpdateAccountLayout": {
            const layout = JSON.parse(localStorage.getItem("mio-preview-layout") || '{"mode":"manual"}');
            const patch = args[0];
            if (patch.mode) layout.mode = patch.mode;
            if (typeof patch.hide_zero === "boolean") layout.hide_zero = patch.hide_zero;
            for (const key of ["order", "collapsed"]) {
              if (patch[key]) layout[key] = { ...layout[key], ...patch[key] };
            }
            localStorage.setItem("mio-preview-layout", JSON.stringify(layout));
            return layout;
          }
          case "PreferencesService.SetConfirmLargeChanges": prefs.confirm_large_changes=args[0]; return;
          case "PreferencesService.SetUpDownColors": prefs.up_down_colors=args[0]; return;
          case "PreferencesService.SetIncludeRealEstate": overview.include_real_estate=args[0]; return;
          case "GrantService.List": return grants;
          case "GrantService.Endpoint": return "http://127.0.0.1:7420";
          case "GrantService.Create": {
            const grant = { id: crypto.randomUUID(), label: args[0], client_kind: args[1],
              client_name: "", client_version: "", created_at: new Date().toISOString(),
              last_seen_at: null, revoked_at: null };
            grants.push(grant);
            return { grant, token: "preview-token-only-shown-once" };
          }
          case "GrantService.Revoke": {
            const grant = grants.find(item => item.id === args[0]);
            if (grant) grant.revoked_at = new Date().toISOString();
            return null;
          }
          case "MCPService.Get":
            return { auto_start: mcpAutoStart, connected: true, message: "可写 MCP 已启动，退出 Mio 时关闭。", warning: false };
          case "MCPService.SetAutoStart":
            mcpAutoStart = args[0];
            return null;
          case "OverviewService.Get": {
            const requested = args[0] || "";
            const scope = !initialScopeUsed && forcedScope ? forcedScope : requested;
            initialScopeUsed = true;
            return currentOverview(scope);
          }
          case "ChangeService.Explain": {
            const scope = args[3] || "";
            const items = [...effectiveAccountTree().accounts, ...effectiveAccountTree().portfolios];
            const ownerOf = (id) => items.find(item => item.id === id)?.owner || "";
            const accounts = !scope ? changeExplanation.accounts : changeExplanation.accounts.filter((account) => {
              const owner = ownerOf(account.account_id);
              return scope === "__unowned__" ? !owner : owner === scope;
            });
            const onboarding = overview.history
              .filter((point) => point.as_of > args[0] && point.as_of <= args[1])
              .reduce((sum, point) => sum + (point.onboarding_cents || 0), 0);
            const transfer = accounts.reduce((sum, account) => sum + (account.transfer_cents || 0), 0);
            const comparable = changeExplanation.change_cents - onboarding;
            return {
              ...changeExplanation,
              from: args[0],
              to: args[1],
              accounts,
              onboarding_cents: onboarding,
              comparable_change_cents: comparable,
              transfer_cents: transfer,
              market_change_cents: comparable - transfer,
            };
          }
          case "AccountService.List":
            return effectiveAccountTree();
          case "AccountService.AddFamilyMember": {
            const raw = String(args[0] || "").trim();
            if (!raw) throw new Error("成员名称不能为空");
            if ([...raw].length > 30) throw new Error("成员名称不能超过 30 个字");
            if (familyMembers.some(member => member.name.toLowerCase() === raw.toLowerCase())) throw new Error("成员名称已存在");
            const member = {
              id: crypto.randomUUID(), name: raw,
              position: familyMembers.reduce((max, item) => Math.max(max, item.position), -1) + 1,
              created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
            };
            familyMembers.push(member);
            return member;
          }
          case "AccountService.RenameFamilyMember": {
            const [id, rawName] = args;
            const member = familyMembers.find(item => item.id === id);
            if (!member) throw new Error("成员不存在");
            const next = String(rawName || "").trim();
            if (!next) throw new Error("成员名称不能为空");
            if ([...next].length > 30) throw new Error("成员名称不能超过 30 个字");
            if (familyMembers.some(item => item.id !== id && item.name.toLowerCase() === next.toLowerCase())) throw new Error("成员名称已存在");
            const old = member.name;
            member.name = next;
            member.updated_at = new Date().toISOString();
            for (const item of [...accountTree.accounts, ...accountTree.portfolios]) {
              if ((item.owner || "").trim().toLowerCase() === old.trim().toLowerCase()) item.owner = next;
            }
            return member;
          }
          case "AccountService.DeleteFamilyMember": {
            const member = familyMembers.find(item => item.id === args[0]);
            if (!member) throw new Error("成员不存在");
            const tree = effectiveAccountTree();
            const count = [...tree.accounts, ...tree.portfolios].filter(item => (item.owner || "") === member.name).length;
            if (count > 0) throw new Error(`该成员名下还有 ${count} 个账户，请先改归属后再删除`);
            familyMembers.splice(familyMembers.indexOf(member), 1);
            return null;
          }
          case "AccountService.SavePortfolio":
          case "AccountService.SaveAccount": {
            const input = args[0];
            if (name === "AccountService.SaveAccount" && !input.id) {
              if (accountTree.accounts.some(a => !a.archived && a.name === input.name)) throw new Error("同名账户已存在");
              if (input.owner && !familyMembers.some(member => member.name.toLowerCase() === input.owner.toLowerCase())) {
                familyMembers.push({
                  id: crypto.randomUUID(), name: input.owner,
                  position: familyMembers.reduce((max, item) => Math.max(max, item.position), -1) + 1,
                  created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
                });
              }
              const item = { ...input, id: crypto.randomUUID() };
              accountTree.accounts.push(item);
              overview.accounts.push({ account_id: item.id, value_cents: 0, items: [] });
              return item;
            }
            const item = [...accountTree.accounts, ...accountTree.portfolios].find(a => a.id === input.id);
            if (item) Object.assign(item, input);
            if (input.owner && !familyMembers.some(member => member.name.toLowerCase() === input.owner.toLowerCase())) {
              familyMembers.push({
                id: crypto.randomUUID(), name: input.owner,
                position: familyMembers.reduce((max, item) => Math.max(max, item.position), -1) + 1,
                created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
              });
            }
            return item;
          }
          case "AccountService.SubmitOpeningBalance": {
            const [id, cents] = args;
            const item = accountTree.accounts.find(a => a.id === id);
            const signed = item.type === "liability" ? -cents : cents;
            const asOf = overview.as_of;
            item.has_snapshots = true;
            if (prefs.confirm_large_changes) {
              pending.push({ snapshot_id: crypto.randomUUID(), account_id: id, account_name: item.name,
                as_of: asOf, source: "manual", anomalies: [],
                diff: { ...emptyDiff, cash_after_cents: signed, total_after_cents: signed, total_delta_cents: signed } });
              return { status: "pending" };
            }
            Object.assign(item, { latest_value_cents: signed, latest_as_of: asOf });
            Object.assign(overview.accounts.find(a => a.account_id === id), { cash_cents: signed, value_cents: signed, as_of: asOf });
            return { status: "confirmed" };
          }
          case "AccountService.UpdateBalance": {
            const [id, cents, transfer, asOf] = args;
            const item = [...accountTree.accounts, ...accountTree.portfolios].find(a => a.id === id);
            if (!item) throw new Error("账户不存在");
            const signed = item.type === "liability" ? -cents : cents;
            if (prefs.confirm_large_changes) {
              pending.push({ snapshot_id: crypto.randomUUID(), account_id: id, account_name: item.name,
                as_of: asOf, source: "manual", transfer_cents: transfer || 0, anomalies: [],
                diff: { ...emptyDiff, cash_after_cents: signed, total_after_cents: signed, total_delta_cents: signed } });
              return { status: "pending" };
            }
            Object.assign(item, { has_snapshots: true, latest_value_cents: signed, latest_as_of: asOf });
            const overviewItem = overview.accounts.find(a => a.account_id === id);
            if (overviewItem) Object.assign(overviewItem, { cash_cents: signed, value_cents: signed, as_of: asOf, transfer_cents: transfer || 0 });
            return { status: "confirmed" };
          }
          case "TransferService.List": {
            const limit = Number(args[0]) || 20;
            return transfers.slice(0, limit);
          }
          case "TransferService.Create": {
            const [fromID, toID, cents, asOf, note] = args;
            if (!fromID || !toID) throw new Error("请选择转出账户和转入账户");
            if (fromID === toID) throw new Error("转出账户和转入账户不能相同");
            if (!Number.isSafeInteger(cents) || cents <= 0) throw new Error("转账金额必须为正数（整数分）");
            const items = [...accountTree.accounts, ...accountTree.portfolios];
            const from = items.find(item => item.id === fromID);
            const to = items.find(item => item.id === toID);
            if (!from || !to) throw new Error("账户不存在");
            for (const [direction, item] of [["转出", from], ["转入", to]]) {
              if (item.archived) throw new Error(`账户「${item.name}」已归档`);
              if (item.has_children) throw new Error(`账户「${item.name}」下有组合，${direction}必须记在具体组合上`);
              if ((item.currency || "CNY").toUpperCase() !== "CNY") throw new Error("内部转账目前只支持 CNY 账户");
              if (item.latest_as_of && asOf < item.latest_as_of) {
                throw new Error(`转账日期 ${asOf} 不能早于${direction}账户「${item.name}」最近的已确认快照 ${item.latest_as_of}`);
              }
            }
            const fromOverview = overview.accounts.find(a => a.account_id === fromID);
            const toOverview = overview.accounts.find(a => a.account_id === toID);
            const fromCash = fromOverview ? (fromOverview.cash_cents ?? fromOverview.value_cents) : null;
            if (fromOverview && fromCash < cents) throw new Error(`账户「${from.name}」现金余额不足，无法转出`);
            const fromNote = `内部转账：转出至「${to.name}」` + (note ? ` · 备注：${note}` : "");
            const toNote = `内部转账：来自「${from.name}」` + (note ? ` · 备注：${note}` : "");
            const seq = transfers.length + 1;
            const fromSnapshot = { id: `snp_trf_preview_${seq}_from`, as_of: asOf, cash_cents: fromOverview ? fromCash - cents : null, items: [], transfer_cents: -cents, source: "manual", source_note: fromNote };
            const toSnapshot = { id: `snp_trf_preview_${seq}_to`, as_of: asOf, cash_cents: toOverview ? (toOverview.cash_cents ?? toOverview.value_cents) + cents : null, items: [], transfer_cents: cents, source: "manual", source_note: toNote };
            const transfer = {
              id: `trf_preview_${seq}`,
              as_of: asOf,
              from_account_id: fromID,
              from_account_name: from.name,
              to_account_id: toID,
              to_account_name: to.name,
              amount_cents: cents,
              note: note || "",
              status: prefs.confirm_large_changes ? "pending" : "confirmed",
              from_snapshot_id: fromSnapshot.id,
              to_snapshot_id: toSnapshot.id,
              from_snapshot: fromSnapshot,
              to_snapshot: toSnapshot,
              created_at: "2026-10-18T12:00:00Z",
            };
            if (!prefs.confirm_large_changes) {
              if (fromOverview) {
                Object.assign(fromOverview, {
                  cash_cents: fromCash - cents,
                  value_cents: fromOverview.value_cents - cents,
                  as_of: asOf,
                  transfer_cents: -cents,
                  source_note: fromNote,
                });
              }
              if (toOverview) {
                Object.assign(toOverview, {
                  cash_cents: (toOverview.cash_cents ?? toOverview.value_cents) + cents,
                  value_cents: toOverview.value_cents + cents,
                  as_of: asOf,
                  transfer_cents: cents,
                  source_note: toNote,
                });
              }
              Object.assign(from, { latest_value_cents: fromOverview?.value_cents ?? from.latest_value_cents, latest_as_of: asOf });
              Object.assign(to, { latest_value_cents: toOverview?.value_cents ?? to.latest_value_cents, latest_as_of: asOf });
            }
            transfers.unshift(transfer);
            return transfer;
          }
          case "TransferService.Undo": {
            const transfer = transfers.find(item => item.id === args[0]);
            if (!transfer) throw new Error("内部转账不存在");
            if (transfer.status !== "confirmed") throw new Error("只有两侧快照都已确认且仍是各自最新已确认快照的内部转账才能撤销");
            transfer.status = "undone";
            transfer.undone_at = "2026-10-18T12:05:00Z";
            const fromOverview = overview.accounts.find(a => a.account_id === transfer.from_account_id);
            const toOverview = overview.accounts.find(a => a.account_id === transfer.to_account_id);
            if (fromOverview) {
              Object.assign(fromOverview, {
                cash_cents: (fromOverview.cash_cents ?? fromOverview.value_cents) + transfer.amount_cents,
                value_cents: fromOverview.value_cents + transfer.amount_cents,
                transfer_cents: 0,
                source_note: "",
              });
            }
            if (toOverview) {
              Object.assign(toOverview, {
                cash_cents: (toOverview.cash_cents ?? toOverview.value_cents) - transfer.amount_cents,
                value_cents: toOverview.value_cents - transfer.amount_cents,
                transfer_cents: 0,
                source_note: "",
              });
            }
            return transfer;
          }
          case "RecurringService.List":
            return recurringPlans.map(recurringPlanView);
          case "RecurringService.Runs": {
            const [planID, limit] = args;
            const rows = recurringRuns
              .filter((run) => !planID || run.plan_id === planID)
              .slice()
              .sort((a, b) => (a.month === b.month
                ? String(b.created_at).localeCompare(String(a.created_at))
                : (a.month < b.month ? 1 : -1)));
            return rows.slice(0, Number(limit) || 30);
          }
          case "RecurringService.Save": {
            const input = args[0] || {};
            const name = String(input.name || "").trim();
            if (!name) throw new Error("name 不能为空");
            if (!["transfer", "deposit"].includes(input.kind)) throw new Error("kind 必须是 transfer 或 deposit");
            if (!Number.isSafeInteger(input.amount_cents) || input.amount_cents <= 0) throw new Error("金额必须为正数（整数分）");
            if (!Number.isInteger(input.day_of_month) || input.day_of_month < 1 || input.day_of_month > 28) throw new Error("每月日必须在 1 到 28 之间");
            if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(String(input.start_month || ""))) throw new Error("start_month: 月份格式应为 YYYY-MM");
            if (input.kind === "transfer") {
              if (!input.from_account_id) throw new Error("from_account_id is required for transfer plans");
              if (input.from_account_id === input.to_account_id) throw new Error("转出账户和转入账户不能相同");
            } else if (input.from_account_id) {
              throw new Error("deposit 计划不需要 from_account_id");
            }
            if (input.id) {
              const plan = recurringPlans.find((item) => item.id === input.id);
              if (!plan) throw new Error("周期计划不存在");
              Object.assign(plan, {
                name, amount_cents: input.amount_cents, day_of_month: input.day_of_month,
                start_month: input.start_month, note: input.note || "", updated_at: "2026-10-18T12:00:00Z",
              });
              return recurringPlanView(plan);
            }
            const plan = {
              id: `rpl_preview_${recurringPlans.length + 1}`,
              name, kind: input.kind,
              from_account_id: input.kind === "transfer" ? input.from_account_id : "",
              from_account_name: input.kind === "transfer" ? recurringAccountName(input.from_account_id) : "",
              to_account_id: input.to_account_id,
              to_account_name: recurringAccountName(input.to_account_id),
              amount_cents: input.amount_cents, day_of_month: input.day_of_month,
              start_month: input.start_month, active: true, note: input.note || "",
              created_at: "2026-10-18T12:00:00Z", updated_at: "2026-10-18T12:00:00Z",
            };
            recurringPlans.push(plan);
            return recurringPlanView(plan);
          }
          case "RecurringService.SetActive": {
            const [id, active] = args;
            const plan = recurringPlans.find((item) => item.id === id);
            if (!plan) throw new Error("周期计划不存在");
            plan.active = Boolean(active);
            plan.updated_at = "2026-10-18T12:00:00Z";
            return recurringPlanView(plan);
          }
          case "RecurringService.Delete": {
            const index = recurringPlans.findIndex((item) => item.id === args[0]);
            if (index < 0) throw new Error("周期计划不存在");
            recurringPlans.splice(index, 1);
            return null;
          }
          case "RecurringService.SkipMonth": {
            const [planID, rawMonth] = args;
            const plan = recurringPlans.find((item) => item.id === planID);
            if (!plan) throw new Error("周期计划不存在");
            if (!plan.active) throw new Error("计划已暂停，不能跳过");
            const month = rawMonth || "2026-10";
            if (month < plan.start_month) throw new Error(`月份 ${month} 早于计划起始月 ${plan.start_month}`);
            if (recurringRuns.some((run) => run.plan_id === planID && run.month === month)) {
              throw new Error("该周期计划当月已有执行记录");
            }
            const run = {
              id: `rpr_preview_${recurringRuns.length + 1}`,
              plan_id: plan.id, plan_name: plan.name, kind: plan.kind,
              month, as_of: `${month}-${String(plan.day_of_month).padStart(2, "0")}`,
              amount_cents: plan.amount_cents, status: "skipped", reason: "手动跳过本月",
              created_at: "2026-10-18T12:00:00Z",
            };
            recurringRuns.push(run);
            return run;
          }
          case "RecurringService.UndoRun": {
            const run = recurringRuns.find((item) => item.id === args[0]);
            if (!run) throw new Error("周期执行记录不存在");
            if (run.status === "undone") throw new Error("该周期执行已撤销，不能重复撤销");
            if (!run.transfer_id && !run.snapshot_id) throw new Error("该执行记录没有可撤销的转账或快照");
            if (run.status !== "confirmed") throw new Error("只有已确认且仍是账户最新已确认快照的周期执行才能撤销");
            run.status = "undone";
            if (run.transfer_id) {
              const transfer = transfers.find((item) => item.id === run.transfer_id);
              if (transfer) {
                transfer.status = "undone";
                transfer.undone_at = "2026-10-18T12:05:00Z";
              }
            }
            return run;
          }
          case "PurposeService.Pending":
            return purposeChanges;
          case "PurposeService.Submit": {
            const input = args[0];
            const change = { id: crypto.randomUUID(), action: input.action,
              before: purposes.find(p => p.id === input.purpose_id),
              status: prefs.confirm_large_changes ? "pending" : "confirmed",
              message: prefs.confirm_large_changes ? "用途变更已提交，待确认" : "用途变更已直接生效" };
            if (input.action === "assign") {
              const tree = effectiveAccountTree();
              const item = [...tree.accounts, ...tree.portfolios].find(a => a.id === input.account_id);
              if (!item) throw new Error("账户不存在");
              if (item.archived) throw new Error("已归档账户不能分配用途");
              const parent = tree.accounts.find(a => a.id === item.parent_id);
              change.inherit = input.purpose_id === "inherit";
              if (change.inherit && !parent) throw new Error("只有组合可以跟随上级账户用途");
              if (!change.inherit && !purposes.some(p => p.id === input.purpose_id)) throw new Error("请选择已有用途");
              const target = change.inherit ? purposes.find(p => p.id === parent.purpose_id) : purposes.find(p => p.id === input.purpose_id);
              if (!target) throw new Error("请选择已有用途");
              change.after = target;
              change.before = purposes.find(p => p.id === item.purpose_id);
              change.was_inherited = Boolean(item.inherits_purpose);
              change.account_id = item.id;
              change.account_name = item.parent_id ? `${parent?.name || "上级账户"} / ${item.name}` : item.name;
            } else if (input.action !== "delete") {
              change.after = { id: input.purpose_id || crypto.randomUUID(), name: input.name, target_cents: input.target_cents };
            }
            if (change.status === "pending") purposeChanges.push(change);
            else applyPurposeChange(change);
            return change;
          }
          case "PurposeService.Confirm":
          case "PurposeService.Reject": {
            const index = purposeChanges.findIndex(c => c.id === args[0]);
            if (index < 0) return;
            if (name === "PurposeService.Confirm") applyPurposeChange(purposeChanges[index]);
            purposeChanges.splice(index, 1);
            return;
          }
          case "CashFlowService.Get":
            return cashFlowPage(args[0] || {});
          case "CashFlowService.Save": {
            const input = args[0] || {};
            if (!input.month || !/^\d{4}-(0[1-9]|1[0-2])$/.test(input.month)) throw new Error("month 不是合法月份，格式为 YYYY-MM");
            if (!String(input.category || "").trim()) throw new Error("category 不能为空");
            if (!(input.amount_cents > 0)) throw new Error("amount_cents 须为正整数（分）");
            if (!familyMembers.some(member => member.name === input.member)) throw new Error(`成员 "${input.member}" 不存在`);
            if (input.id) {
              const item = cashFlows.find(row => row.id === input.id);
              if (!item) throw new Error("收支记录不存在");
              Object.assign(item, {
                month: input.month, occurred_on: input.occurred_on || "",
                member: input.member, direction: input.direction, category: input.category,
                amount_cents: input.amount_cents, note: input.note || "",
              });
              return item;
            }
            const created = {
              id: "cf_preview_" + (cashFlows.length + 1), month: input.month,
              occurred_on: input.occurred_on || "", member: input.member, direction: input.direction,
              category: input.category, amount_cents: input.amount_cents, note: input.note || "",
              source: "manual", created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
            };
            cashFlows.push(created);
            return created;
          }
          case "CashFlowService.Delete": {
            const index = cashFlows.findIndex(row => row.id === args[0]);
            if (index < 0) throw new Error("收支记录不存在");
            cashFlows.splice(index, 1);
            return null;
          }
          case "CashFlowService.Import": {
            const input = args[0] || {};
            let imported = 0;
            let duplicates = 0;
            const externalKey = row => `${row.external_id || ""}\u0000${row.direction || ""}\u0000${Number(row.amount_cents) || 0}`;
            const compositeKey = row => `${row.occurred_on || ""}\u0000${Number(row.amount_cents) || 0}\u0000${row.direction || ""}\u0000${String(row.member || "").trim().toLowerCase()}\u0000${row.category || ""}\u0000${row.note || ""}`;
            const existingExternal = new Set(cashFlows.filter(row => row.external_id).map(externalKey));
            const existingComposite = new Set(cashFlows.map(compositeKey));
            for (const item of input.items || []) {
              if (!item.month || !/^\d{4}-(0[1-9]|1[0-2])$/.test(item.month)) throw new Error("month 不是合法月份，格式为 YYYY-MM");
              if (!String(item.category || "").trim()) throw new Error("category 不能为空");
              if (!(item.amount_cents > 0)) throw new Error("amount_cents 须为正整数（分）");
              if (!familyMembers.some(member => member.name === item.member)) throw new Error(`成员 "${item.member}" 不存在`);
              if (item.external_id) {
                const key = externalKey(item);
                if (existingExternal.has(key)) {
                  duplicates += 1;
                  continue;
                }
                existingExternal.add(key);
              } else {
                const key = compositeKey(item);
                if (existingComposite.has(key)) {
                  duplicates += 1;
                  continue;
                }
                existingComposite.add(key);
              }
              const created = {
                id: "cf_preview_" + (cashFlows.length + 1), month: item.month,
                occurred_on: item.occurred_on || "", member: item.member, direction: item.direction,
                category: item.category, amount_cents: item.amount_cents, note: item.note || "",
                source: input.source || "导入", created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
              };
              if (item.external_id) created.external_id = item.external_id;
              cashFlows.push(created);
              imported += 1;
            }
            return { imported, duplicates };
          }
          case "PlanService.Plans":
            return planProgress;
          case "PlanService.IndexBoard":
            if (page === "indexes-empty") return { as_of: "", sources: [], rows: [] };
            if (page === "indexes-no-history") return indexBoard({ history: false });
            return indexBoard();
          case "PlanService.Candidates":
            return planCandidates;
          case "PlanService.SetAccount": {
            const [accountID, enabled, baseUnits, unitCents] = args;
            if (!enabled) return null;
            const existing = planProgress.find(plan => plan.account_id === accountID);
            if (existing) {
              existing.base_units = baseUnits;
              existing.unit_cents = unitCents;
              return existing;
            }
            const account = [...effectiveAccountTree().accounts, ...effectiveAccountTree().portfolios]
              .find(item => item.id === accountID);
            const created = {
              account_id: accountID, name: account?.name || accountID, base_units: baseUnits,
              unit_cents: unitCents, target_units: "0", my_units: "0", external_units: "0",
              total_units: "0", gap_units: "0", items: [],
            };
            planProgress.push(created);
            return created;
          }
          case "PlanService.SetCategory": {
            const [code, category] = args;
            const value = Number(category);
            for (const plan of planProgress) {
              for (const item of plan.items || []) {
                if (item.code !== code) continue;
                item.category = value;
                item.category_name = value ? (mockCategoryNames[value] || "未分类") : "未分类";
              }
            }
            return { code, category: value };
          }
          case "PlanService.SetIndex": {
            const [code, indexName] = args;
            const value = String(indexName || "").trim();
            for (const plan of planProgress) {
              let changed = false;
              for (const item of plan.items || []) {
                if (item.code !== code) continue;
                item.index_name = value;
                changed = true;
              }
              if (changed) recomputeIndexGroups(plan);
            }
            return { code, index_name: value };
          }
          case "PlanService.SetTarget":
          case "PlanService.SetUnits":
          case "PlanService.Link":
          case "PlanService.SetLinkUnits":
          case "PlanService.Unlink": {
            const accountID = args[0];
            return planProgress.find(plan => plan.account_id === accountID) || planProgress[0] || null;
          }
          case "PurposeService.Get": {
            const tree = effectiveAccountTree();
            return {
              purposes: purposes.map(purpose => ({ ...purpose })),
              accounts: [...tree.accounts, ...tree.portfolios].map(item => ({
                id: item.id,
                name: item.name,
                platform: item.platform || "",
                type: item.type,
                currency: item.currency,
                owner: item.owner || "",
                parent_id: item.parent_id || "",
                archived: Boolean(item.archived),
                purpose_id: item.purpose_id || "unclassified",
                inherits_purpose: Boolean(item.inherits_purpose),
              })),
            };
          }
          case "PendingService.List":
            return pending;
          case "EfundService.Preview":
            return preview;
          case "EfundService.Remap":
            return preview;
          case "EfundService.Import":
            importFinished = true;
            return importResult;
          case "EfundService.Refresh":
            return currentPreview();
          case "EfundService.UndoSnapshot":
            undoneSnapshots.add(args[0]);
            return null;
          case "EfundService.ClearSession":
          case "PendingService.Approve":
          case "PendingService.Reject":
            return null;
          case "LoanService.Preview":
            return {
              payment_cents: w(7286.42),
              last_payment_cents: w(6950.00),
              next_date: "2026-11-08",
              remaining_interest_cents: w(278615.2),
              last_date: "2044-08-08",
            };
          case "LoanService.PreviewHistory": {
            const periods = Array.from({ length: 24 }, (_, index) => {
              const date = new Date(2026, 10 + index, 18);
              const principalCents = w(3210 + index * 18);
              const rate = index >= 12 ? 4.2 : 4.9;
              const interestCents = Math.round((w(1200000) - index * w(4000)) * rate / 1200);
              return {
                period: index + 1,
                date: `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-18`,
                annual_rate: rate.toFixed(2),
                payment_cents: principalCents + interestCents,
                principal_cents: principalCents,
                interest_cents: interestCents,
                balance_cents: Math.max(0, w(1200000) - (index + 1) * w(4100)),
                rate_split: index === 12,
                principal_rule: "",
              };
            });
            return {
              next_payment: { period: 1, date: periods[0].date, payment_cents: periods[0].payment_cents },
              balance_cents: w(1200000),
              remaining_periods: 240,
              remaining_interest_cents: w(285000),
              history: { prepayments: [] },
              paid_periods: 0,
              paid_principal_cents: 0,
              paid_interest_cents: 0,
              paid_total_cents: 0,
              periods,
            };
          }
          default:
            return null;
        }
      },
    },
  };

  async function openPage(target) {
    const nav = document.querySelector(`.nav-item[data-view="${target}"]`);
    nav.click();
    await waitFor(() => nav.getAttribute("aria-current") === "page");
  }

  async function loadImport() {
    await openPage("efund");
    const input = document.getElementById("efund-file");
    const file = new File(["mock"], "持有信息-2026-10-18.xlsx", {
      type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    });
    const transfer = new DataTransfer();
    transfer.items.add(file);
    input.files = transfer.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
    await waitFor(() => !document.getElementById("efund-parse").disabled);
    document.getElementById("efund-parse").click();
    await waitFor(() => document.querySelector("#efund-result .efund-group"));
    if (page !== "import-done") return;
    const run = [...document.querySelectorAll("#efund-result button")]
      .find((button) => button.textContent.trim() === "全部导入并确认");
    if (!run) throw new Error("找不到全部导入按钮");
    run.click();
    await waitFor(() => document.querySelector("#efund-result .efund-complete"), 12000);
  }

  async function boot() {
    try {
      await waitFor(() => document.querySelector("#overview-view:not([hidden]) #accounts tr"));
      if (page === "home-hide-zero") {
        const checkbox = document.getElementById("account-hide-zero");
        await waitFor(() => checkbox && !checkbox.disabled);
        checkbox.click();
        await waitFor(() => document.getElementById("account-count").textContent.includes("隐藏"));
      }
      if (params.get("change") === "1" || page === "home-change") {
        const button = document.getElementById("change-explain");
        await waitFor(() => button && !button.hidden);
        button.click();
        await waitFor(() => document.getElementById("change-dialog").open && document.querySelector("#change-accounts .change-account"));
      }
      if (params.get("expand")) {
        const withItems = new Set(overview.accounts.filter((a) => (a.items || []).length).map((a) => a.account_id));
        for (const account of overview.accounts) {
          if (account.parent_id && withItems.has(account.account_id)) withItems.add(account.parent_id);
        }
        for (const toggle of document.querySelectorAll("#accounts [data-account-toggle]")) {
          if (withItems.has(toggle.dataset.accountToggle)) toggle.click();
        }
      }
      if (page === "account-edit") {
        await openPage("accounts");
        const group = '#accounts-tree [data-group="investment"]';
        await waitFor(() => document.querySelector(group));
        const toggle = document.querySelector(group);
        if (toggle.getAttribute("aria-expanded") === "false") toggle.click();
        const editor = '[data-edit-id="acc_broker"]';
        await waitFor(() => document.querySelector(editor));
        document.querySelector(editor).click();
        await waitFor(() => document.getElementById("account-edit-panel").open);
      } else if (["inbox", "topics", "drafts", "board", "board-moved", "article", "edit", "edit-conflict", "quick-note", "new-topic"].includes(page)) {
        const target = { "board-moved": "board", article: "board", edit: "drafts", "edit-conflict": "drafts", "quick-note": "inbox", "new-topic": "topics" };
        await openPage(target[page] || page);
        await waitFor(() => document.querySelector(".article-link"));
        if (page === "board-moved") {
          const card = document.querySelector('[data-path="writing/topics/bridge.md"]');
          const drafts = document.querySelector('[data-column="drafts"]');
          const dataTransfer = new DataTransfer();
          for (const [element, type] of [[card, "dragstart"], [drafts, "dragover"], [drafts, "drop"], [card, "dragend"]]) {
            element.dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer }));
          }
          await waitFor(() => drafts.isConnected === false && document.querySelector('[data-column="drafts"] [data-path="writing/drafts/bridge.md"]')
            && document.getElementById("status").textContent === "已移到草稿");
        } else if (page === "quick-note" || page === "new-topic") {
          document.getElementById("content-new").click();
          await waitFor(() => document.querySelector("#content-create[open] #create-submit:enabled"));
          document.getElementById(page === "quick-note" ? "create-body" : "create-title").value =
            page === "quick-note" ? "下次用方格纸试一只纸舟。" : "纸桥的第二次试验";
        } else if (["article", "edit", "edit-conflict"].includes(page)) {
          document.querySelector(".article-link").click();
          await waitFor(() => document.querySelector("#article-body p"));
          if (page !== "article") {
            document.getElementById("article-toggle").click();
            await waitFor(() => !document.getElementById("article-editor").hidden);
            const editor = document.getElementById("article-text");
            editor.value += "\n\n沿中线对折纸翼，再展开。";
            editor.dispatchEvent(new Event("input", { bubbles: true }));
            if (page === "edit-conflict") {
              document.getElementById("article-save").click();
              await waitFor(() => !document.getElementById("article-reload").hidden);
            }
          }
        }
      } else if (page === "content-pending") {
        document.getElementById("asset-pending-panel").before(document.getElementById("content-pending-panel"));
        await openPage("pending");
        await waitFor(() => document.querySelector("#content-changes details[open] .content-added") &&
          document.querySelector("#content-changes .warn-tag"));
      } else if (page === "indexes" || page.startsWith("indexes-")) {
        await openPage("indexes");
        await waitFor(() => document.querySelector("#indexes-view:not([hidden]) #index-empty:not([hidden]), #indexes-view:not([hidden]) #index-rows tr"));
        const sortActions = {
          "indexes-sort-pe-asc": ["pe_ttm", 1, "ascending"],
          "indexes-sort-pe-desc": ["pe_ttm", 2, "descending"],
          "indexes-sort-low-asc": ["from_low_pct", 1, "ascending"],
          "indexes-sort-target-desc": ["target_units", 2, "descending"],
        };
        const action = sortActions[page];
        if (action) {
          const [key, clicks, want] = action;
          const button = document.querySelector(`[data-index-sort="${key}"]`);
          for (let i = 0; i < clicks; i += 1) button.click();
          await waitFor(() => document.querySelector(`th[data-sort-header="${key}"]`).getAttribute("aria-sort") === want);
        }
        if (page === "indexes-scrolled") {
          const body = document.getElementById("index-body");
          if (body.scrollHeight > body.clientHeight + 1) {
            body.scrollTop = Math.round(body.scrollHeight / 2);
            await waitFor(() => body.scrollTop > 0);
          } else {
            // 窄窗口/矮窗口下表格卡片按自然高度展开，滚动的是整页而不是卡片。
            const root = document.scrollingElement;
            root.scrollTop = Math.round((root.scrollHeight - window.innerHeight) / 2);
            await waitFor(() => root.scrollTop > 0);
          }
        }
      } else if (page === "cash-flows" || page === "cash-flows-empty" || page === "cash-flows-add"
        || page === "cash-flows-add-error" || page === "cash-flows-member" || page === "cash-flows-detail"
        || page === "cash-flows-delete" || page === "cash-flows-import" || page === "cash-flows-import-done") {
        await openPage("cash-flows");
        await waitFor(() => document.querySelector("#cash-flow-cards .kpi"));
        if (page === "cash-flows-empty") {
          await waitFor(() => document.querySelector("#cash-flow-list-empty:not([hidden])"));
        } else if (page === "cash-flows-import" || page === "cash-flows-import-done") {
          document.getElementById("cash-flow-import").click();
          await waitFor(() => document.getElementById("cash-flow-import-dialog").open
            && document.querySelector("#cash-flow-import-member option"));
          const input = document.getElementById("cash-flow-import-file");
          const file = new File([wechatImportSample], "微信支付账单_2026-10.csv", { type: "text/csv" });
          const transfer = new DataTransfer();
          transfer.items.add(file);
          input.files = transfer.files;
          input.dispatchEvent(new Event("change", { bubbles: true }));
          await waitFor(() => !document.getElementById("cash-flow-import-result").hidden
            && document.getElementById("cash-flow-import-summary").textContent.includes("可导入 2 条"));
          if (page === "cash-flows-import-done") {
            document.getElementById("cash-flow-import-submit").click();
            await waitFor(() => !document.getElementById("cash-flow-import-dialog").open
              && document.getElementById("status").textContent === "已导入 2 条，跳过 3 条");
          }
        } else if (page === "cash-flows-add" || page === "cash-flows-add-error") {
          document.getElementById("cash-flow-add").click();
          await waitFor(() => document.getElementById("cash-flow-dialog").open
            && document.querySelector("#cash-flow-form [name=member] option"));
          const form = document.getElementById("cash-flow-form");
          form.elements.category.value = "生活";
          form.elements.note.value = "虚构新记录";
          if (page === "cash-flows-add-error") {
            form.elements.amount.value = "0";
            document.getElementById("cash-flow-submit").click();
            await waitFor(() => !document.getElementById("cash-flow-form-error").hidden);
          } else {
            form.elements.amount.value = "1280.50";
            await waitFor(() => document.getElementById("cash-flow-dialog").open);
          }
        } else if (page === "cash-flows-member") {
          const tab = () => [...document.querySelectorAll("#cash-flow-scope .scope-tab")]
            .find(button => button.textContent.trim() === "示例成员B");
          if (!tab()) throw new Error("找不到成员筛选按钮");
          tab().click();
          // 重新加载后筛选按钮会重建，必须重新查询当前 DOM 里的按钮。
          await waitFor(() => tab()?.classList.contains("on")
            && ![...document.querySelectorAll("#cash-flow-rows tr")].some(row => row.textContent.includes("示例成员A")));
        } else if (page === "cash-flows-detail") {
          // 明细在 1280×900 下会落到首屏之外，预览里只保留明细面板，便于单独截图。
          await waitFor(() => document.querySelector("#cash-flow-rows tr"));
          for (const selector of [".cash-flow-range-panel", "#cash-flow-cards", "#cash-flow-months-wrap",
            "#cash-flow-expense-categories", "#cash-flow-income-categories"]) {
            const target = document.querySelector(selector);
            const panel = target.closest(".panel");
            if (panel && panel.id !== "cash-flow-dialog") panel.hidden = true;
          }
        } else if (page === "cash-flows-delete") {
          const remove = document.querySelector('#cash-flow-rows [aria-label^="删除"]');
          if (!remove) throw new Error("找不到删除按钮");
          remove.click();
          await waitFor(() => document.getElementById("cash-flow-delete-dialog").open);
        }
      } else if (page === "plans-index") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
        document.querySelector('#plan-view-toggle [data-view-mode="index"]').click();
        await waitFor(() => document.querySelector(".plan-index-row"));
      } else if (page === "plans-external") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows .plan-external-toggle"));
        const toggle = [...document.querySelectorAll("#plan-item-rows .plan-external-toggle")]
          .find(button => button.closest("tr").textContent.includes("华宝医疗ETF联接C"));
        if (!toggle) throw new Error("找不到外部关联展开按钮");
        const target = toggle.dataset.externalToggle;
        toggle.click();
        await waitFor(() => !document.getElementById(`${target}-details`).hidden);
        document.getElementById(`${target}-details`).scrollIntoView({ block: "center" });
      } else if (page === "plans-index-external") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
        document.querySelector('#plan-view-toggle [data-view-mode="index"]').click();
        await waitFor(() => document.querySelector(".plan-index-row"));
        const toggle = document.querySelector("#plan-item-rows .plan-external-toggle");
        const target = toggle.dataset.externalToggle;
        toggle.click();
        await waitFor(() => !document.getElementById(`${target}-details`).hidden);
        document.getElementById(`${target}-details`).scrollIntoView({ block: "center" });
      } else if (page === "plans-nobase") {
        await openPage("plans");
        await waitFor(() => document.querySelector('[data-plan="acc_dividend"]'));
        document.querySelector('[data-plan="acc_dividend"]').click();
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
      } else if (page === "plans-add") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
        document.getElementById("plan-account-add").click();
        await waitFor(() => !document.getElementById("plan-setup").hidden &&
          document.querySelector("#plan-setup-form select option"));
      } else if (page === "plans-link") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
        const consumer = [...document.querySelectorAll("#plan-item-rows tr")]
          .find(row => row.textContent.includes("虚构消费"));
        consumer.querySelector('[data-action="link"]').click();
        await waitFor(() => document.getElementById("plan-link-dialog").open);
      } else if (page === "plans-scrolled") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
        const wrap = document.querySelector(".plan-table-wrap");
        if (wrap.scrollHeight > wrap.clientHeight + 1) {
          wrap.scrollTop = wrap.scrollHeight;
          await waitFor(() => wrap.scrollTop > 0);
        } else {
          // 窄窗口/矮窗口下卡片列表按自然高度展开，滚动的是整页而不是卡片。
          const root = document.scrollingElement;
          root.scrollTop = root.scrollHeight;
          await waitFor(() => root.scrollTop > 0);
        }
      } else if (page === "plans-savebar") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
        const input = document.querySelector("#plan-item-rows input");
        input.value = String(Number(input.value || 0) + 1);
        input.dispatchEvent(new Event("input", { bubbles: true }));
        const category = document.querySelector("#plan-item-rows [data-category]");
        category.value = category.value === "8" ? "7" : String(Number(category.value) + 1);
        category.dispatchEvent(new Event("change", { bubbles: true }));
        await waitFor(() => document.getElementById("plan-savebar-text").textContent.includes("类别 1 处"));
      } else if (page === "plans-saved") {
        await openPage("plans");
        await waitFor(() => document.querySelector("#plan-item-rows tr"));
        const category = document.querySelector("#plan-item-rows [data-category]");
        const code = category.dataset.code;
        const next = category.value === "8" ? "7" : String(Number(category.value) + 1);
        const label = [...category.options].find(option => option.value === next)?.textContent || "";
        category.value = next;
        category.dispatchEvent(new Event("change", { bubbles: true }));
        await waitFor(() => !document.getElementById("plan-savebar").hidden);
        document.getElementById("plan-save").click();
        const inNewGroup = () => {
          const row = [...document.querySelectorAll("#plan-item-rows .plan-item-row")]
            .find(entry => entry.querySelector(`[data-category][data-code="${code}"]`));
          if (!row) return false;
          let prev = row.previousElementSibling;
          while (prev && !prev.classList.contains("plan-category-row")) prev = prev.previousElementSibling;
          return Boolean(prev && prev.textContent.includes(`${next} ${label}`));
        };
        await waitFor(() => document.getElementById("plan-savebar").hidden
          && document.querySelector(`#plan-item-rows [data-category][data-code="${code}"]`)?.value === next
          && inNewGroup());
      } else if (page.startsWith("accounts")) {
        await openPage("accounts");
        await waitFor(() => document.querySelector("#accounts-scope .scope-tab"));
        if (page === "accounts-member") {
          const scope = params.get("scope") || "示例成员A";
          const tab = document.querySelector(`#accounts-scope .scope-tab[data-scope="${CSS.escape(scope)}"]`);
          if (!tab) throw new Error("找不到成员范围按钮");
          tab.click();
          await waitFor(() => document.querySelector("#accounts-tree .manage-group") &&
            !document.querySelector('#accounts-tree [data-account-row="acc_cash"]'));
        } else if (page === "accounts-add-empty") {
          document.getElementById("account-member-add-open").click();
          await waitFor(() => document.getElementById("family-member-add-panel").open);
          document.querySelector("#family-member-add [type=submit]").click();
          await waitFor(() => !document.getElementById("family-member-add-error").hidden);
        } else if (page === "accounts-add-success") {
          document.getElementById("account-member-add-open").click();
          await waitFor(() => document.getElementById("family-member-add-panel").open);
          const input = document.querySelector('#family-member-add [name="name"]');
          input.value = "示例成员C";
          input.dispatchEvent(new Event("input", { bubbles: true }));
          document.querySelector("#family-member-add [type=submit]").click();
          await waitFor(() => document.querySelector('#accounts-scope .scope-tab[data-scope="示例成员C"]'));
          document.querySelector('#accounts-scope .scope-tab[data-scope="示例成员C"]').click();
          await waitFor(() => document.querySelector("#accounts-tree .empty.compact")?.textContent.includes("示例成员C还没有账户"));
        } else if (page === "accounts-transfer-list") {
          await waitFor(() => document.querySelector("#accounts-tree .manage-group") && document.querySelector("#transfer-rows tr"));
          for (const selector of [".family-members-panel", "#accounts-tree", "#accounts-view .manage-toolbar"]) {
            const panel = document.querySelector(selector);
            if (panel) panel.style.display = "none";
          }
        } else if (page.startsWith("accounts-recurring")) {
          await waitFor(() => document.querySelector("#accounts-tree .manage-group")
            && document.querySelector("#recurring-plan-rows tr")
            && document.querySelector("#recurring-run-rows tr"));
          if (page === "accounts-recurring") {
            for (const selector of [".family-members-panel", "#accounts-tree", "#accounts-view .manage-toolbar", "#transfers-panel"]) {
              const panel = document.querySelector(selector);
              if (panel) panel.style.display = "none";
            }
          }
          const dialog = document.getElementById("recurring-dialog");
          const form = document.getElementById("recurring-form");
          if (page === "accounts-recurring-new") {
            document.getElementById("recurring-open").click();
            await waitFor(() => dialog.open);
            const set = (name, value) => {
              const control = form.elements[name];
              control.value = value;
              control.dispatchEvent(new Event("change", { bubbles: true }));
            };
            set("name", "示例公积金缴存");
            set("kind", "deposit");
            set("to_account_id", "acc_cash");
            set("amount", "4250.00");
            set("day_of_month", "22");
            set("start_month", "2026-11");
            set("note", "每月缴存");
          } else if (page === "accounts-recurring-edit") {
            document.querySelector('#recurring-plan-rows [data-edit-recurring="rpl_preview_02"]').click();
            await waitFor(() => dialog.open);
          } else if (page === "accounts-recurring-skip") {
            document.querySelector('#recurring-plan-rows [data-skip-recurring="rpl_preview_03"]').click();
            await waitFor(() => document.getElementById("recurring-confirm-dialog").open);
          } else if (page === "accounts-recurring-undo") {
            document.querySelector('#recurring-run-rows [data-undo-recurring="rpr_preview_01"]').click();
            await waitFor(() => document.getElementById("recurring-confirm-dialog").open);
          } else if (page === "accounts-recurring-delete") {
            document.querySelector('#recurring-plan-rows [data-delete-recurring="rpl_preview_04"]').click();
            await waitFor(() => document.getElementById("recurring-confirm-dialog").open);
          }
        } else if (page === "accounts-transfer" || page === "accounts-transfer-done" || page === "accounts-transfer-undo") {
          await waitFor(() => document.querySelector("#accounts-tree .manage-group") && document.querySelector("#transfer-rows tr"));
          document.getElementById("transfer-open").click();
          await waitFor(() => document.getElementById("transfer-dialog").open);
          const form = document.getElementById("transfer-form");
          const set = (name, value) => {
            const control = form.elements[name];
            control.value = value;
            control.dispatchEvent(new Event("change", { bubbles: true }));
          };
          set("from_account_id", "acc_cash");
          set("to_account_id", "acc_new");
          set("amount", "2000.00");
          set("note", "虚构备用金调拨");
          await waitFor(() => form.elements.as_of.value === "2026-10-18");
          if (page !== "accounts-transfer") {
            form.querySelector('[type="submit"]').click();
            if (page === "accounts-transfer-done") {
              await waitFor(() => !document.getElementById("transfer-dialog").open
                && document.getElementById("status").textContent.includes("内部转账已记录")
                && document.querySelector('#transfer-rows tr[data-transfer-id="trf_preview_4"]'));
            } else {
              await waitFor(() => !document.getElementById("transfer-dialog").open
                && document.querySelector('#transfer-rows [data-undo-transfer="trf_preview_4"]'));
              document.querySelector('#transfer-rows [data-undo-transfer="trf_preview_4"]').click();
              await waitFor(() => document.getElementById("transfer-undo-dialog").open);
            }
          }
        } else {
          await waitFor(() => document.querySelector("#accounts-tree .manage-group"));
        }
      } else if (page.startsWith("settings-backups")) {
        await openPage("settings");
        await waitFor(() => document.querySelector("#module-content:enabled") && document.querySelector("#data-backup-rows tr"));
        for (const panel of document.querySelectorAll("#settings-view > .panel.guide")) {
          if (!panel.querySelector("#data-backup-rows")) panel.hidden = true;
        }
        if (page === "settings-backups-confirm") {
          const restore = [...document.querySelectorAll("#data-backup-rows button")]
            .find(button => button.textContent.trim() === "恢复");
          if (!restore) throw new Error("找不到恢复按钮");
          restore.click();
          for (let i = 0; i < 20 && !document.getElementById("data-confirm-dialog").open; i += 1) {
            await Promise.resolve();
          }
          if (!document.getElementById("data-confirm-dialog").open) throw new Error("恢复确认弹窗未打开");
        }
      } else if (page === "purposes" || page === "purposes-assign" || page === "purposes-assign-moved") {
        await openPage("purposes");
        await waitFor(() => document.querySelector("#purpose-rows tr"));
        if (page !== "purposes") {
          const button = document.querySelector('#purpose-rows [data-purpose-assign="unclassified"]');
          if (!button) throw new Error("找不到未分类的分配账户按钮");
          button.click();
          await waitFor(() => document.getElementById("purpose-accounts-dialog").open
            && document.querySelector('#purpose-account-list [data-purpose-account="acc_home"] select'));
          if (page === "purposes-assign-moved") {
            const select = document.querySelector('#purpose-account-list [data-purpose-account="acc_home"] select');
            select.value = "retirement";
            select.dispatchEvent(new Event("change", { bubbles: true }));
            await waitFor(() => !document.querySelector('#purpose-account-list [data-purpose-account="acc_home"]')
              && document.querySelector('#purpose-rows [data-purpose-assign="unclassified"]')?.closest("tr")?.textContent.includes("80,644.00"));
          }
        }
      } else if (page === "loan" || page === "loan-history") {
        await openPage("accounts");
        await waitFor(() => document.querySelector("#accounts-tree .manage-row"));
        const loanButton = document.querySelector("#accounts-tree .manage-loan-shortcut")
          || [...document.querySelectorAll("#accounts-tree button")].find(button => button.textContent.includes("修改还款计划"));
        if (!loanButton) throw new Error("找不到贷款账户按钮");
        loanButton.click();
        await waitFor(() => !document.getElementById("loan-view").hidden && document.querySelector(".loan-form"));
        const form = document.querySelector(".loan-form");
        const set = (selector, value) => {
          const input = form.querySelector(selector);
          if (!input) throw new Error("找不到贷款字段：" + selector);
          input.value = value;
          input.dispatchEvent(new Event("input", { bubbles: true }));
        };
        if (page === "loan-history") {
          form.querySelector('.loan-mode [data-seg="history"]').click();
          await waitFor(() => !form.querySelector(".loan-history-fields").hidden);
          set(".loan-principal-history", "1200000.00");
          set(".loan-first-date", "2026-10-18");
          set(".loan-total-periods", "240");
          set(".loan-initial-rate", "4.90");
          await waitFor(() => document.querySelector("#loan-view .schedule-body tr"));
        } else {
          set(".loan-principal", "1286800.00");
          set(".loan-rate", "3.10");
          set(".loan-periods", "214");
          await waitFor(() => document.querySelector(".pv-payment").textContent.includes("¥"));
        }
      } else if (["pending", "settings", "plans", "plans-narrow"].includes(page)) {
        await openPage(page === "plans-narrow" ? "plans" : page);
        const selector = { pending: "#list .account",
          settings: "#module-content:enabled", plans: "#plan-item-rows tr" }[page === "plans-narrow" ? "plans" : page];
        await waitFor(() => document.querySelector(selector));
      } else if (page === "import" || page === "import-done") await loadImport();
      await document.fonts.ready;
      const contentHidden = document.getElementById("content-nav").hidden;
      const ready = contentHidden ? rawPage + "-content-off" : rawPage;
      document.documentElement.dataset.previewReady = ready + (previewColors === "green_up" ? "-green-up" : "");
      window.__uiPreviewReady = true;
    } catch (error) {
      const status = document.getElementById("status");
      status.hidden = false;
      status.className = "status error";
      status.textContent = `静态预览失败：${error.message}`;
      console.error(error);
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot, { once: true });
  } else {
    boot();
  }
})();
