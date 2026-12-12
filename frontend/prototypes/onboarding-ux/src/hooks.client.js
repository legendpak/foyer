// PROTOTYPE: record every CSP violation, show it on /csp and send it to the Go server's log.
window.__csp = [];
document.addEventListener('securitypolicyviolation', (e) => {
	const v = { directive: e.effectiveDirective, blocked: e.blockedURI, source: e.sourceFile, line: e.lineNumber, sample: e.sample, disposition: e.disposition, page: location.pathname };
	window.__csp.push(v);
	window.dispatchEvent(new CustomEvent('csp-violation', { detail: v }));
	fetch('/csp-log', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(v) }).catch(() => {});
});
