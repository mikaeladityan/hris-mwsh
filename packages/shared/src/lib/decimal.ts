// Round-trip through the decimal text instead of a scaled epsilon: stable at any magnitude up to the
// schema caps. `value * 100` drifts by more than 1e-8 above about 10,000,000 (#144).
export const hasMaxDecimals = (decimals: number) => (value: number): boolean =>
  Number(value.toFixed(decimals)) === value;
