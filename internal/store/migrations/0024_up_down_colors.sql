-- 涨跌颜色约定：red_up = 红涨绿跌（默认，中国大陆习惯），green_up = 绿涨红跌（欧美习惯）。
-- 只影响涨跌和盈亏数字的颜色，状态色、错误色和负债金额颜色保持不变。
ALTER TABLE preferences ADD COLUMN up_down_colors TEXT NOT NULL DEFAULT 'red_up'
    CHECK (up_down_colors IN ('red_up', 'green_up'));
