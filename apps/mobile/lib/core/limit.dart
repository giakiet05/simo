/// How close spending is to the limit of its category.
enum LimitState { ok, near, over }

/// The used part, in percent, from which a limit counts as close. The server uses the same number.
const _near = 75;

/// Compares spending with a monthly limit.
({double percent, double over, LimitState state}) limitUse(double total, double limit) {
  final percent = limit > 0 ? total / limit * 100 : (total > 0 ? 100.0 : 0.0);
  final state = total > limit ? LimitState.over : (percent >= _near ? LimitState.near : LimitState.ok);
  return (percent: percent, over: total > limit ? total - limit : 0, state: state);
}
