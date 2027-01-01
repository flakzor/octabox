// Suspend body-level app modals while authentication is required, without discarding drafts.
function createSessionViews({ document }) {
  let suspended = null;
  function suspend() {
    if (suspended) return;
    suspended = [];
    for (const modal of document.querySelectorAll('body > .modal')) {
      suspended.push([modal, modal.inert]);
      modal.inert = true;
    }
    document.body.classList.add('session-locked');
  }
  function resume() {
    if (!suspended) return;
    for (const [modal, previous] of suspended) modal.inert = previous;
    suspended = null;
    document.body.classList.remove('session-locked');
  }
  return Object.freeze({
    suspend,
    resume,
    isSuspended: () => suspended !== null,
  });
}
const sessionViews = createSessionViews({ document });
