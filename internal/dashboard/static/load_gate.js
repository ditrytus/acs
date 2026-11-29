// The page loads the board for each stream event, and events come faster than
// the loads end.

// createLoadGate gives a function that runs load, one at a time. A call during
// a load asks for one more load after it. All such calls share that one load.
// It starts after the last of them, so it reads what each of them wrote. The
// promise of a call ends when the load that serves the call ends.
//
// load gets a signal that aborts after limit milliseconds, for its requests: a
// request with no answer would hold every later load.
export function createLoadGate(load, limit = 30000) {
  let running = null;
  let next = null;
  const start = () => {
    running = load(AbortSignal.timeout(limit)).finally(() => {
      if (!next) running = null;
    });
    return running;
  };
  return () => {
    if (!running) return start();
    next ||= running
      .catch(() => {})
      .then(() => {
        next = null;
        return start();
      });
    return next;
  };
}

// drawnSequence is the last event that every answer of one load covers.
export function drawnSequence(sequences) {
  return Math.min(...sequences);
}
