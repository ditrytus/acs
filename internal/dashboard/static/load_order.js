// The page loads the board once for each stream event, and the answers can
// end in any order.

// createLoadOrder numbers the loads of the page, so that an older load never
// replaces what a newer one brought.
export function createLoadOrder() {
  let started = 0;
  let applied = 0;
  return {
    start: () => ++started,
    // apply takes the answers of a load, unless a newer load's are in.
    apply: (load) => {
      if (load < applied) return false;
      applied = load;
      return true;
    },
    superseded: (load) => load < applied,
  };
}

// drawnSequence is the last event that every answer of one load covers.
export function drawnSequence(sequences) {
  return Math.min(...sequences);
}
