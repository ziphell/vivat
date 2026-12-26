var e=Object.create,t=Object.defineProperty,n=Object.getOwnPropertyDescriptor,r=Object.getOwnPropertyNames,i=Object.getPrototypeOf,a=Object.prototype.hasOwnProperty,o=(e,t)=>()=>(t||(e((t={exports:{}}).exports,t,t.exports),e=null),t.exports),s=(e,i,o,s)=>{if(i&&typeof i==`object`||typeof i==`function`)for(let c of r(i))!a.call(e,c)&&c!==o&&(s=n(i,c),t(e,c,{get:s&&s.get&&!s.configurable?s.get:()=>i[c],enumerable:!s||s.enumerable}));return e},c=(n,r,o)=>(o=n==null?{}:e(i(n)),s(r||!n||!n.__esModule||!a.call(n,`default`)?t(o,`default`,{value:n,enumerable:!0}):o,n));(function(){let e=document.createElement(`link`).relList;if(e&&e.supports&&e.supports(`modulepreload`))return;for(let e of document.querySelectorAll(`link[rel="modulepreload"]`))t(e);new MutationObserver(e=>{for(let n of e)if(n.type===`childList`)for(let e of n.addedNodes)e.tagName===`LINK`&&e.rel===`modulepreload`&&t(e)}).observe(document,{childList:!0,subtree:!0});function t(e){var t;if(e.ep)return;e.ep=!0;let n=(t={},e.integrity&&(t.integrity=e.integrity),e.referrerPolicy&&(t.referrerPolicy=e.referrerPolicy),t.credentials=e.crossOrigin===`use-credentials`?`include`:e.crossOrigin===`anonymous`?`omit`:`same-origin`,t);fetch(e.href,n)}})();var l=o((e=>{var t=Symbol.for(`react.transitional.element`),n=Symbol.for(`react.portal`),r=Symbol.for(`react.fragment`),i=Symbol.for(`react.strict_mode`),a=Symbol.for(`react.profiler`),o=Symbol.for(`react.consumer`),s=Symbol.for(`react.context`),c=Symbol.for(`react.forward_ref`),l=Symbol.for(`react.suspense`),u=Symbol.for(`react.memo`),d=Symbol.for(`react.lazy`),f=Symbol.for(`react.activity`),p=Symbol.for(`react.view_transition`),m=Symbol.iterator,h={isMounted:function(){return!1},enqueueForceUpdate:function(){},enqueueReplaceState:function(){},enqueueSetState:function(){}},g=Object.assign,_={};function v(e,t,n){this.props=e,this.context=t,this.refs=_,this.updater=n||h}v.prototype.isReactComponent={},v.prototype.setState=function(e,t){if(typeof e!=`object`&&typeof e!=`function`&&e!=null)throw Error(`takes an object of state variables to update or a function which returns an object of state variables.`);this.updater.enqueueSetState(this,e,t,`setState`)},v.prototype.forceUpdate=function(e){this.updater.enqueueForceUpdate(this,e,`forceUpdate`)};function y(){}y.prototype=v.prototype;function b(e,t,n){this.props=e,this.context=t,this.refs=_,this.updater=n||h}var x=b.prototype=new y;x.constructor=b,g(x,v.prototype),x.isPureReactComponent=!0;var S=Array.isArray;function C(){}var w={H:null,A:null,T:null,S:null},T=Object.prototype.hasOwnProperty;function E(e,n,r){var i=r.ref;return{$$typeof:t,type:e,key:n,ref:i===void 0?null:i,props:r}}function D(e){return typeof e==`object`&&!!e&&e.$$typeof===t}var O=/\/+/g;function k(e,t){return typeof e==`object`&&e&&e.key!=null?function(e){var t={"=":`=0`,":":`=2`};return`$`+e.replace(/[=:]/g,function(e){return t[e]})}(``+e.key):t.toString(36)}function A(e){switch(e.status){case`fulfilled`:return e.value;case`rejected`:throw e.reason;default:switch(typeof e.status==`string`?e.then(C,C):(e.status=`pending`,e.then(function(t){e.status===`pending`&&(e.status=`fulfilled`,e.value=t)},function(t){e.status===`pending`&&(e.status=`rejected`,e.reason=t)})),e.status){case`fulfilled`:return e.value;case`rejected`:throw e.reason}}throw e}function j(e,r,i,a,o){var s=typeof e;(s===`undefined`||s===`boolean`)&&(e=null);var c=!1;if(e===null)c=!0;else switch(s){case`bigint`:case`string`:case`number`:c=!0;break;case`object`:switch(e.$$typeof){case t:case n:c=!0;break;case d:return c=e._init,j(c(e._payload),r,i,a,o)}}if(c)return o=o(e),c=a===``?`.`+k(e,0):a,S(o)?(i=``,c!=null&&(i=c.replace(O,`$&/`)+`/`),j(o,r,i,``,function(e){return e})):o!=null&&(D(o)&&(o=function(e,t){return E(e.type,t,e.props)}(o,i+(o.key==null||e&&e.key===o.key?``:(``+o.key).replace(O,`$&/`)+`/`)+c)),r.push(o)),1;c=0;var l=a===``?`.`:a+`:`;if(S(e))for(var u=0;u<e.length;u++)a=e[u],s=l+k(a,u),c+=j(a,r,i,s,o);else if(typeof(u=function(e){return typeof e!=`object`||!e?null:typeof(e=m&&e[m]||e[`@@iterator`])==`function`?e:null}(e))==`function`)for(e=u.call(e),u=0;!(a=e.next()).done;)a=a.value,s=l+k(a,u++),c+=j(a,r,i,s,o);else if(s===`object`){if(typeof e.then==`function`)return j(A(e),r,i,a,o);throw r=String(e),Error(`Objects are not valid as a React child (found: `+(r===`[object Object]`?`object with keys {`+Object.keys(e).join(`, `)+`}`:r)+`). If you meant to render a collection of children, use an array instead.`)}return c}function M(e,t,n){if(e==null)return e;var r=[],i=0;return j(e,r,``,``,function(e){return t.call(n,e,i++)}),r}function N(e){if(e._status===-1){var t=(0,e._result)();t.then(function(n){(e._status===0||e._status===-1)&&(e._status=1,e._result=n,t.status===void 0&&(t.status=`fulfilled`,t.value=n))},function(n){(e._status===0||e._status===-1)&&(e._status=2,e._result=n,t.status===void 0&&(t.status=`rejected`,t.reason=n))}),e._status===-1&&(e._status=0,e._result=t)}if(e._status===1)return e._result.default;throw e._result}var P=typeof reportError==`function`?reportError:function(e){if(typeof window==`object`&&typeof window.ErrorEvent==`function`){var t=new window.ErrorEvent(`error`,{bubbles:!0,cancelable:!0,message:typeof e==`object`&&e&&typeof e.message==`string`?String(e.message):String(e),error:e});if(!window.dispatchEvent(t))return}else if(typeof process==`object`&&typeof process.emit==`function`){process.emit(`uncaughtException`,e);return}console.error(e)};function ee(e){var t=w.T,n={};n.types=t===null?null:t.types,w.T=n;try{var r=e(),i=w.S;i!==null&&i(n,r),typeof r==`object`&&r&&typeof r.then==`function`&&r.then(C,P)}catch(e){P(e)}finally{t!==null&&n.types!==null&&(t.types=n.types),w.T=t}}function te(e){var t=w.T;if(t!==null){var n=t.types;n===null?t.types=[e]:n.indexOf(e)===-1&&n.push(e)}else ee(te.bind(null,e))}var F={map:M,forEach:function(e,t,n){M(e,function(){t.apply(this,arguments)},n)},count:function(e){var t=0;return M(e,function(){t++}),t},toArray:function(e){return M(e,function(e){return e})||[]},only:function(e){if(!D(e))throw Error(`React.Children.only expected to receive a single React element child.`);return e}};e.Activity=f,e.Children=F,e.Component=v,e.Fragment=r,e.Profiler=a,e.PureComponent=b,e.StrictMode=i,e.Suspense=l,e.ViewTransition=p,e.__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE=w,e.__COMPILER_RUNTIME={__proto__:null,c:function(e){return w.H.useMemoCache(e)}},e.addTransitionType=te,e.cache=function(e){return function(){return e.apply(null,arguments)}},e.cacheSignal=function(){return null},e.cloneElement=function(e,t,n){if(e==null)throw Error(`The argument must be a React element, but you passed `+e+`.`);var r=g({},e.props),i=e.key;if(t!=null)for(a in t.key!==void 0&&(i=``+t.key),t)!T.call(t,a)||a===`key`||a===`__self`||a===`__source`||a===`ref`&&t.ref===void 0||(r[a]=t[a]);var a=arguments.length-2;if(a===1)r.children=n;else if(1<a){for(var o=Array(a),s=0;s<a;s++)o[s]=arguments[s+2];r.children=o}return E(e.type,i,r)},e.createContext=function(e){return e={$$typeof:s,_currentValue:e,_currentValue2:e,_threadCount:0,Provider:null,Consumer:null},e.Provider=e,e.Consumer={$$typeof:o,_context:e},e},e.createElement=function(e,t,n){var r,i={},a=null;if(t!=null)for(r in t.key!==void 0&&(a=``+t.key),t)T.call(t,r)&&r!==`key`&&r!==`__self`&&r!==`__source`&&(i[r]=t[r]);var o=arguments.length-2;if(o===1)i.children=n;else if(1<o){for(var s=Array(o),c=0;c<o;c++)s[c]=arguments[c+2];i.children=s}if(e&&e.defaultProps)for(r in o=e.defaultProps)i[r]===void 0&&(i[r]=o[r]);return E(e,a,i)},e.createRef=function(){return{current:null}},e.forwardRef=function(e){return{$$typeof:c,render:e}},e.isValidElement=D,e.lazy=function(e){return{$$typeof:d,_payload:{_status:-1,_result:e},_init:N}},e.memo=function(e,t){return{$$typeof:u,type:e,compare:t===void 0?null:t}},e.startTransition=ee,e.unstable_useCacheRefresh=function(){return w.H.useCacheRefresh()},e.use=function(e){return w.H.use(e)},e.useActionState=function(e,t,n){return w.H.useActionState(e,t,n)},e.useCallback=function(e,t){return w.H.useCallback(e,t)},e.useContext=function(e){return w.H.useContext(e)},e.useDebugValue=function(){},e.useDeferredValue=function(e,t){return w.H.useDeferredValue(e,t)},e.useEffect=function(e,t){return w.H.useEffect(e,t)},e.useEffectEvent=function(e){return w.H.useEffectEvent(e)},e.useId=function(){return w.H.useId()},e.useImperativeHandle=function(e,t,n){return w.H.useImperativeHandle(e,t,n)},e.useInsertionEffect=function(e,t){return w.H.useInsertionEffect(e,t)},e.useLayoutEffect=function(e,t){return w.H.useLayoutEffect(e,t)},e.useMemo=function(e,t){return w.H.useMemo(e,t)},e.useOptimistic=function(e,t){return w.H.useOptimistic(e,t)},e.useReducer=function(e,t,n){return w.H.useReducer(e,t,n)},e.useRef=function(e){return w.H.useRef(e)},e.useState=function(e){return w.H.useState(e)},e.useSyncExternalStore=function(e,t,n){return w.H.useSyncExternalStore(e,t,n)},e.useTransition=function(){return w.H.useTransition()},e.version=`19.3.1`})),u=o(((e,t)=>{t.exports=l()})),d=o((e=>{function t(e,t){var n=e.length;for(e.push(t);0<n;){var r=n-1>>>1,a=e[r];if(0<i(a,t))e[r]=t,e[n]=a,n=r;else break}}function n(e){return e.length===0?null:e[0]}function r(e){if(e.length===0)return null;var t=e[0],n=e.pop();if(n!==t){e[0]=n;for(var r=0,a=e.length,o=a>>>1;r<o;){var s=2*(r+1)-1,c=e[s],l=s+1,u=e[l];if(0>i(c,n))l<a&&0>i(u,c)?(e[r]=u,e[l]=n,r=l):(e[r]=c,e[s]=n,r=s);else if(l<a&&0>i(u,n))e[r]=u,e[l]=n,r=l;else break}}return t}function i(e,t){var n=e.sortIndex-t.sortIndex;return n===0?e.id-t.id:n}if(e.unstable_now=void 0,typeof performance==`object`&&typeof performance.now==`function`){var a=performance;e.unstable_now=function(){return a.now()}}else{var o=Date,s=o.now();e.unstable_now=function(){return o.now()-s}}var c=[],l=[],u=1,d=null,f=3,p=!1,m=!1,h=!1,g=!1,_=typeof setTimeout==`function`?setTimeout:null,v=typeof clearTimeout==`function`?clearTimeout:null,y=typeof setImmediate<`u`?setImmediate:null;function b(e){for(var i=n(l);i!==null;){if(i.callback===null)r(l);else if(i.startTime<=e)r(l),i.sortIndex=i.expirationTime,t(c,i);else break;i=n(l)}}function x(e){if(h=!1,b(e),!m){if(n(c)!==null)m=!0,S||(S=!0,O());else{var t=n(l);t!==null&&j(x,t.startTime-e)}}}var S=!1,C=-1,w=5,T=-1;function E(){return g?!0:!(e.unstable_now()-T<w)}function D(){if(g=!1,S){var t=e.unstable_now();T=t;var i=!0;try{e:{m=!1,h&&(h=!1,v(C),C=-1),p=!0;var a=f;try{t:{for(b(t),d=n(c);d!==null&&!(d.expirationTime>t&&E());){var o=d.callback;if(typeof o==`function`){d.callback=null,f=d.priorityLevel;var s=o(d.expirationTime<=t);if(t=e.unstable_now(),typeof s==`function`){d.callback=s,b(t),i=!0;break t}d===n(c)&&r(c),b(t)}else r(c);d=n(c)}if(d!==null)i=!0;else{var u=n(l);u!==null&&j(x,u.startTime-t),i=!1}}break e}finally{d=null,f=a,p=!1}i=void 0}}finally{i?O():S=!1}}}var O;if(typeof y==`function`)O=function(){y(D)};else if(typeof MessageChannel<`u`){var k=new MessageChannel,A=k.port2;k.port1.onmessage=D,O=function(){A.postMessage(null)}}else O=function(){_(D,0)};function j(t,n){C=_(function(){t(e.unstable_now())},n)}e.unstable_IdlePriority=5,e.unstable_ImmediatePriority=1,e.unstable_LowPriority=4,e.unstable_NormalPriority=3,e.unstable_Profiling=null,e.unstable_UserBlockingPriority=2,e.unstable_cancelCallback=function(e){e.callback=null},e.unstable_forceFrameRate=function(e){0>e||125<e?console.error(`forceFrameRate takes a positive int between 0 and 125, forcing frame rates higher than 125 fps is not supported`):w=0<e?Math.floor(1e3/e):5},e.unstable_getCurrentPriorityLevel=function(){return f},e.unstable_next=function(e){switch(f){case 1:case 2:case 3:var t=3;break;default:t=f}var n=f;f=t;try{return e()}finally{f=n}},e.unstable_requestPaint=function(){g=!0},e.unstable_runWithPriority=function(e,t){switch(e){case 1:case 2:case 3:case 4:case 5:break;default:e=3}var n=f;f=e;try{return t()}finally{f=n}},e.unstable_scheduleCallback=function(r,i,a){var o=e.unstable_now();switch(typeof a==`object`&&a?(a=a.delay,a=typeof a==`number`&&0<a?o+a:o):a=o,r){case 1:var s=-1;break;case 2:s=250;break;case 5:s=0x3fffffff;break;case 4:s=1e4;break;default:s=5e3}return s=a+s,r={id:u++,callback:i,priorityLevel:r,startTime:a,expirationTime:s,sortIndex:-1},a>o?(r.sortIndex=a,t(l,r),n(c)===null&&r===n(l)&&(h?(v(C),C=-1):h=!0,j(x,a-o))):(r.sortIndex=s,t(c,r),m||p||(m=!0,S||(S=!0,O()))),r},e.unstable_shouldYield=E,e.unstable_wrapCallback=function(e){var t=f;return function(){var n=f;f=t;try{return e.apply(this,arguments)}finally{f=n}}}})),f=o(((e,t)=>{t.exports=d()})),p=o((e=>{var t=u();function n(e){var t=`https://react.dev/errors/`+e;if(1<arguments.length){t+=`?args[]=`+encodeURIComponent(arguments[1]);for(var n=2;n<arguments.length;n++)t+=`&args[]=`+encodeURIComponent(arguments[n])}return`Minified React error #`+e+`; visit `+t+` for the full message or use the non-minified dev environment for full errors and additional helpful warnings.`}function r(){}var i={d:{f:r,r:function(){throw Error(n(522))},D:r,C:r,L:r,m:r,X:r,S:r,M:r},p:0,findDOMNode:null},a=Symbol.for(`react.portal`),o=Symbol.for(`react.recoverable`),s=Symbol.for(`react.optimistic_key`),c=t.__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE;function l(e,t){if(e===`font`)return``;if(typeof t==`string`)return t===`use-credentials`?t:``}e.__DOM_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE=i,e.browser=function(e){return{$$typeof:o,_reason:e}},e.createPortal=function(e,t){var r=2<arguments.length&&arguments[2]!==void 0?arguments[2]:null;if(!t||t.nodeType!==1&&t.nodeType!==9&&t.nodeType!==11)throw Error(n(299));return function(e,t,n){var r=3<arguments.length&&arguments[3]!==void 0?arguments[3]:null;return{$$typeof:a,key:r==null?null:r===s?s:``+r,children:e,containerInfo:t,implementation:n}}(e,t,null,r)},e.flushSync=function(e){var t=c.T,n=i.p;try{if(c.T=null,i.p=2,e)return e()}finally{c.T=t,i.p=n,i.d.f()}},e.preconnect=function(e,t){typeof e==`string`&&(t?(t=t.crossOrigin,t=typeof t==`string`?t===`use-credentials`?t:``:void 0):t=null,i.d.C(e,t))},e.prefetchDNS=function(e){typeof e==`string`&&i.d.D(e)},e.preinit=function(e,t){if(typeof e==`string`&&t&&typeof t.as==`string`){var n=t.as,r=l(n,t.crossOrigin),a=typeof t.integrity==`string`?t.integrity:void 0,o=typeof t.fetchPriority==`string`?t.fetchPriority:void 0;n===`style`?i.d.S(e,typeof t.precedence==`string`?t.precedence:void 0,{crossOrigin:r,integrity:a,fetchPriority:o}):n===`script`&&i.d.X(e,{crossOrigin:r,integrity:a,fetchPriority:o,nonce:typeof t.nonce==`string`?t.nonce:void 0})}},e.preinitModule=function(e,t){if(typeof e==`string`){if(typeof t==`object`&&t){if(t.as==null||t.as===`script`){var n=l(t.as,t.crossOrigin);i.d.M(e,{crossOrigin:n,integrity:typeof t.integrity==`string`?t.integrity:void 0,nonce:typeof t.nonce==`string`?t.nonce:void 0,fetchPriority:typeof t.fetchPriority==`string`?t.fetchPriority:void 0})}}else t??i.d.M(e)}},e.preload=function(e,t){if(typeof e==`string`&&typeof t==`object`&&t&&typeof t.as==`string`){var n=t.as,r=l(n,t.crossOrigin);i.d.L(e,n,{crossOrigin:r,integrity:typeof t.integrity==`string`?t.integrity:void 0,nonce:typeof t.nonce==`string`?t.nonce:void 0,type:typeof t.type==`string`?t.type:void 0,fetchPriority:typeof t.fetchPriority==`string`?t.fetchPriority:void 0,referrerPolicy:typeof t.referrerPolicy==`string`?t.referrerPolicy:void 0,imageSrcSet:typeof t.imageSrcSet==`string`?t.imageSrcSet:void 0,imageSizes:typeof t.imageSizes==`string`?t.imageSizes:void 0,media:typeof t.media==`string`?t.media:void 0})}},e.preloadModule=function(e,t){if(typeof e==`string`){if(t){var n=l(t.as,t.crossOrigin);i.d.m(e,{as:typeof t.as==`string`&&t.as!==`script`?t.as:void 0,crossOrigin:n,integrity:typeof t.integrity==`string`?t.integrity:void 0,nonce:typeof t.nonce==`string`?t.nonce:void 0,fetchPriority:typeof t.fetchPriority==`string`?t.fetchPriority:void 0})}else i.d.m(e)}},e.requestFormReset=function(e){i.d.r(e)},e.unstable_batchedUpdates=function(e,t){return e(t)},e.useFormState=function(e,t,n){return c.H.useFormState(e,t,n)},e.useFormStatus=function(){return c.H.useHostTransitionStatus()},e.version=`19.3.1`})),m=o(((e,t)=>{function n(){if(typeof __REACT_DEVTOOLS_GLOBAL_HOOK__<`u`&&typeof __REACT_DEVTOOLS_GLOBAL_HOOK__.checkDCE==`function`)try{__REACT_DEVTOOLS_GLOBAL_HOOK__.checkDCE(n)}catch(e){console.error(e)}}n(),t.exports=p()})),h=o((e=>{var t=f(),n=u(),r=m();function i(e){var t=`https://react.dev/errors/`+e;if(1<arguments.length){t+=`?args[]=`+encodeURIComponent(arguments[1]);for(var n=2;n<arguments.length;n++)t+=`&args[]=`+encodeURIComponent(arguments[n])}return`Minified React error #`+e+`; visit `+t+` for the full message or use the non-minified dev environment for full errors and additional helpful warnings.`}function a(e){for(var t=e,n=t;n&&!n.alternate;)(t=n).flags&4098&&(e=t.return),n=t.return;for(;t.return;)t=t.return;return t.tag===3?e:null}function o(e){if(e.tag===13){var t=e.memoizedState;if(t===null&&(e=e.alternate)!==null&&(t=e.memoizedState),t!==null)return t.dehydrated}return null}function s(e){if(e.tag===31){var t=e.memoizedState;if(t===null&&(e=e.alternate)!==null&&(t=e.memoizedState),t!==null)return t.dehydrated}return null}function c(e){if(a(e)!==e)throw Error(i(188))}function l(e){var t=e.alternate;if(!t){if((t=a(e))===null)throw Error(i(188));return t===e?e:null}for(var n=e,r=t;;){var o=n.return;if(o===null)break;var s=o.alternate;if(s===null){if((r=o.return)!==null){n=r;continue}break}if(o.child===s.child){for(s=o.child;s;){if(s===n)return c(o),e;if(s===r)return c(o),t;s=s.sibling}throw Error(i(188))}if(n.return!==r.return)n=o,r=s;else{for(var l=!1,u=o.child;u;){if(u===n){l=!0,n=o,r=s;break}if(u===r){l=!0,r=o,n=s;break}u=u.sibling}if(!l){for(u=s.child;u;){if(u===n){l=!0,n=s,r=o;break}if(u===r){l=!0,r=s,n=o;break}u=u.sibling}if(!l)throw Error(i(189))}}if(n.alternate!==r)throw Error(i(190))}if(n.tag!==3)throw Error(i(188));return n.stateNode.current===n?e:t}function d(e){var t=e.tag;if(t===5||t===26||t===27||t===6)return e;for(e=e.child;e!==null;){if((t=d(e))!==null)return t;e=e.sibling}return null}function p(e,t,n,r,i,a){for(;e!==null;){if((e.tag===5||e.tag===27||e.tag===6)&&n(e,r,i,a)||(e.tag!==22||e.memoizedState===null)&&(t||e.tag!==5&&e.tag!==27)&&p(e.child,t,n,r,i,a))return!0;e=e.sibling}return!1}function h(e){for(e=e.return;e!==null;){if(e.tag===3||e.tag===5||e.tag===27)return e;e=e.return}return null}function g(e){var t=!1;for(e=e.return;e!==null&&(e.tag===4&&(t=!0),e.tag!==3&&e.tag!==5&&e.tag!==27);)e=e.return;return t}function _(e){var t=[null,null],n=h(e);return n===null||v(t,e,n.child,{foundSelf:!1}),t}function v(e,t,n,r){for(;n!==null;){if(n===t)r.foundSelf=!0;else if(n.tag===5||n.tag===27||n.tag===6){if(r.foundSelf)return e[1]=n,!0;e[0]=n}else if((n.tag!==22||n.memoizedState===null)&&v(e,t,n.child,r))return!0;n=n.sibling}return!1}function y(e){switch(e.tag){case 5:case 27:case 6:return e.stateNode;case 3:return e.stateNode.containerInfo;default:throw Error(i(559))}}var b=null,x=null;function S(e,t,n){return e===n||e===t&&(b=e,!0)}function C(e,t,n){return e===n?(x=e,!1):e===t&&(x!==null&&(b=e),!0)}function w(e){if(e===null)return null;do e=e===null?null:e.return;while(e&&e.tag!==5&&e.tag!==27&&e.tag!==3);return e||null}function T(e,t,n){for(var r=0,i=e;i;i=n(i))r++;i=0;for(var a=t;a;a=n(a))i++;for(;0<r-i;)e=n(e),r--;for(;0<i-r;)t=n(t),i--;for(;r--;){if(e===t||t!==null&&e===t.alternate)return e;e=n(e),t=n(t)}return null}var E=Object.assign,D=Symbol.for(`react.element`),O=Symbol.for(`react.transitional.element`),k=Symbol.for(`react.portal`),A=Symbol.for(`react.fragment`),j=Symbol.for(`react.strict_mode`),M=Symbol.for(`react.profiler`),N=Symbol.for(`react.consumer`),P=Symbol.for(`react.context`),ee=Symbol.for(`react.forward_ref`),te=Symbol.for(`react.suspense`),F=Symbol.for(`react.suspense_list`),ne=Symbol.for(`react.memo`),I=Symbol.for(`react.lazy`),L=Symbol.for(`react.activity`),re=Symbol.for(`react.legacy_hidden`),ie=Symbol.for(`react.memo_cache_sentinel`),R=Symbol.for(`react.view_transition`),z=Symbol.for(`react.recoverable`),ae=Symbol.iterator;function oe(e){return typeof e!=`object`||!e?null:typeof(e=ae&&e[ae]||e[`@@iterator`])==`function`?e:null}var se=Symbol.for(`react.client.reference`);function ce(e){if(e==null)return null;if(typeof e==`function`)return e.$$typeof===se?null:e.displayName||e.name||null;if(typeof e==`string`)return e;switch(e){case A:return`Fragment`;case M:return`Profiler`;case j:return`StrictMode`;case te:return`Suspense`;case F:return`SuspenseList`;case L:return`Activity`;case R:return`ViewTransition`}if(typeof e==`object`)switch(e.$$typeof){case k:return`Portal`;case P:return e.displayName||`Context`;case N:return(e._context.displayName||`Context`)+`.Consumer`;case ee:var t=e.render;return e=e.displayName,e||=(e=t.displayName||t.name||``)===``?`ForwardRef`:`ForwardRef(`+e+`)`;case ne:return(t=e.displayName||null)===null?ce(e.type)||`Memo`:t;case I:t=e._payload,e=e._init;try{return ce(e(t))}catch{}}return null}var B=Array.isArray,V=n.__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE,H=r.__DOM_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE,le={pending:!1,data:null,method:null,action:null},ue=[],U=-1;function de(e){return{current:e}}function W(e){0>U||(e.current=ue[U],ue[U]=null,U--)}function G(e,t){U++,ue[U]=e.current,e.current=t}var fe=de(null),pe=de(null),me=de(null),K=de(null);function he(e,t){switch(G(me,t),G(pe,e),G(fe,null),t.nodeType){case 9:case 11:e=(e=t.documentElement)&&(e=e.namespaceURI)?ib(e):0;break;default:if(e=t.tagName,t=t.namespaceURI)t=ib(t),e=ab(t,e);else switch(e){case`svg`:e=1;break;case`math`:e=2;break;default:e=0}}W(fe),G(fe,e)}function ge(){W(fe),W(pe),W(me)}function _e(e){var t=e.memoizedState;t!==null&&(_5._currentValue=t.memoizedState,G(K,e)),t=fe.current;var n=ab(t,e.type);t!==n&&(G(pe,e),G(fe,n))}function ve(e){pe.current===e&&(W(fe),W(pe)),K.current===e&&(W(K),_5._currentValue=le)}var ye,be;function xe(e){if(ye===void 0)try{throw Error()}catch(e){var t=e.stack.trim().match(/\n( *(at )?)/);ye=t&&t[1]||``,be=-1<e.stack.indexOf(`
    at`)?` (<anonymous>)`:-1<e.stack.indexOf(`@`)?`@unknown:0:0`:``}return`
`+ye+e+be}var Se=!1;function Ce(e,t){if(!e||Se)return``;Se=!0;var n=Error.prepareStackTrace;Error.prepareStackTrace=void 0;try{var r={DetermineComponentFrameRoot:function(){try{if(t){var n=function(){throw Error()};if(Object.defineProperty(n.prototype,"props",{set:function(){throw Error()}}),typeof Reflect==`object`&&Reflect.construct){try{Reflect.construct(n,[])}catch(e){var r=e}Reflect.construct(e,[],n)}else{try{n.call()}catch(e){r=e}n=!1;try{var i=Object.getOwnPropertyDescriptor(e.prototype,`props`);Object.defineProperty(e.prototype,"props",{configurable:!0,set:function(){throw Error()}}),n=!0,new e}finally{n&&(i===void 0?delete e.prototype.props:Object.defineProperty(e.prototype,"props",i))}}}else{try{throw Error()}catch(e){r=e}(n=e())&&typeof n.catch==`function`&&n.catch(function(){})}}catch(e){if(e&&r&&typeof e.stack==`string`)return[e.stack,r.stack]}return[null,null]}};r.DetermineComponentFrameRoot.displayName=`DetermineComponentFrameRoot`;var i=Object.getOwnPropertyDescriptor(r.DetermineComponentFrameRoot,`name`);i&&i.configurable&&Object.defineProperty(r.DetermineComponentFrameRoot,"name",{value:`DetermineComponentFrameRoot`});var a=r.DetermineComponentFrameRoot(),o=a[0],s=a[1];if(o&&s){var c=o.split(`
`),l=s.split(`
`);for(i=r=0;r<c.length&&!c[r].includes(`DetermineComponentFrameRoot`);)r++;for(;i<l.length&&!l[i].includes(`DetermineComponentFrameRoot`);)i++;if(r===c.length||i===l.length)for(r=c.length-1,i=l.length-1;1<=r&&0<=i&&c[r]!==l[i];)i--;for(;1<=r&&0<=i;r--,i--)if(c[r]!==l[i]){if(r!==1||i!==1)do if(r--,i--,0>i||c[r]!==l[i]){var u=`
`+c[r].replace(` at new `,` at `);return e.displayName&&u.includes(`<anonymous>`)&&(u=u.replace(`<anonymous>`,e.displayName)),u}while(1<=r&&0<=i);break}}}finally{Se=!1,Error.prepareStackTrace=n}return(n=e?e.displayName||e.name:``)?xe(n):``}function we(e,t){switch(e.tag){case 26:case 27:case 5:return xe(e.type);case 16:return xe(`Lazy`);case 13:return e.child!==t&&t!==null?xe(`Suspense Fallback`):xe(`Suspense`);case 19:return xe(`SuspenseList`);case 0:case 15:return Ce(e.type,!1);case 11:return Ce(e.type.render,!1);case 1:return Ce(e.type,!0);case 31:return xe(`Activity`);case 30:return xe(`ViewTransition`);default:return``}}function Te(e){try{var t=``,n=null;do t+=we(e,n),n=e,e=e.return;while(e);return t}catch(e){return`
Error generating stack: `+e.message+`
`+e.stack}}var Ee=Object.prototype.hasOwnProperty,et=t.unstable_scheduleCallback,tt=t.unstable_cancelCallback,nt=t.unstable_shouldYield,rt=t.unstable_requestPaint,it=t.unstable_now,at=t.unstable_getCurrentPriorityLevel,ot=t.unstable_ImmediatePriority,st=t.unstable_UserBlockingPriority,ct=t.unstable_NormalPriority,lt=t.unstable_LowPriority,ut=t.unstable_IdlePriority,dt=t.log,ft=t.unstable_setDisableYieldValue,pt=null,mt=null;function ht(e){if(typeof dt==`function`&&ft(e),mt&&typeof mt.setStrictMode==`function`)try{mt.setStrictMode(pt,e)}catch{}}var gt=Math.clz32?Math.clz32:function(e){return(e>>>=0)==0?32:31-(_t(e)/vt|0)|0},_t=Math.log,vt=Math.LN2,yt=256,bt=262144,xt=4194304;function St(e){var t=e&42;if(t!==0)return t;switch(e&-e){case 1:return 1;case 2:return 2;case 4:return 4;case 8:return 8;case 16:return 16;case 32:return 32;case 64:return 64;case 128:return 128;case 256:case 512:case 1024:case 2048:case 4096:case 8192:case 16384:case 32768:case 65536:case 131072:return e&-e;case 262144:case 524288:case 1048576:case 2097152:return e&3932160;case 4194304:case 8388608:case 16777216:case 33554432:return e&62914560;case 67108864:return 67108864;case 0x8000000:return 0x8000000;case 268435456:return 268435456;case 536870912:return 536870912;case 0x40000000:return 0;default:return e}}function Ct(e,t,n){var r=e.pendingLanes;if(r===0)return 0;var i=0,a=e.suspendedLanes,o=e.pingedLanes;e=e.warmLanes;var s=r&0x7ffffff;return s===0?(s=r&~a)===0?o===0?n||(n=r&~e)!==0&&(i=St(n)):i=St(o):i=St(s):(r=s&~a)===0?(o&=s)===0?n||(n=s&~e)!==0&&(i=St(n)):i=St(o):i=St(r),i===0?0:t!==0&&t!==i&&(t&a)===0&&(a=i&-i,n=t&-t,a>=n||a===32&&n&4194048)?t:i}function wt(e,t){return(e.pendingLanes&~(e.suspendedLanes&~e.pingedLanes)&t)===0}function Tt(e,t){t&8&&(t|=t&32);var n=e.entangledLanes;if(n!==0)for(e=e.entanglements,n&=t;0<n;){var r=31-gt(n),i=1<<r;t|=e[r],n&=~i}return t}function Et(e,t){switch(e){case 1:case 2:case 4:case 8:case 64:return t+250;case 16:case 32:case 128:case 256:case 512:case 1024:case 2048:case 4096:case 8192:case 16384:case 32768:case 65536:case 131072:case 262144:case 524288:case 1048576:case 2097152:return t+5e3;default:return-1}}function en(){var e=xt;return!((xt<<=1)&62914560)&&(xt=4194304),e}function tn(e){for(var t=[],n=0;31>n;n++)t.push(e);return t}function nn(e,t){e.pendingLanes|=t,t!==268435456&&(e.suspendedLanes=0,e.pingedLanes=0,e.warmLanes=0)}function rn(e,t,n,r,i,a){var o=e.pendingLanes;e.pendingLanes=n,e.suspendedLanes=0,e.pingedLanes=0,e.warmLanes=0,e.expiredLanes&=n,e.entangledLanes&=n,e.errorRecoveryDisabledLanes&=n,e.shellSuspendCounter=0;var s=e.entanglements,c=e.expirationTimes,l=e.hiddenUpdates;for(n=o&~n;0<n;){var u=31-gt(n),d=1<<u;s[u]=0,c[u]=-1;var f=l[u];if(f!==null)for(l[u]=null,u=0;u<f.length;u++){var p=f[u];p!==null&&(p.lane&=-536870913)}n&=~d}r!==0&&an(e,r,0),a!==0&&i===0&&e.tag!==0&&(e.suspendedLanes|=a&~(o&~t))}function an(e,t,n){e.pendingLanes|=t,e.suspendedLanes&=~t;var r=31-gt(t);e.entangledLanes|=t,e.entanglements[r]=e.entanglements[r]|0x40000000|n&261930}function on(e,t){var n=e.entangledLanes|=t;for(e=e.entanglements;n;){var r=31-gt(n),i=1<<r;i&t|e[r]&t&&(e[r]|=t),n&=~i}}function sn(e,t){var n=t&-t;return((n=n&42?1:cn(n))&(e.suspendedLanes|t))===0?n:0}function cn(e){switch(e){case 2:e=1;break;case 8:e=4;break;case 32:e=16;break;case 256:case 512:case 1024:case 2048:case 4096:case 8192:case 16384:case 32768:case 65536:case 131072:case 262144:case 524288:case 1048576:case 2097152:case 4194304:case 8388608:case 16777216:case 33554432:e=128;break;case 268435456:e=0x8000000;break;default:e=0}return e}function ln(e){return e&=-e,2<e?8<e?e&0x7ffffff?32:268435456:8:2}function un(){var e=H.p;return e===0?(e=window.event)===void 0?32:a7(e.type):e}function dn(e,t){var n=H.p;try{return H.p=e,t()}finally{H.p=n}}var fn=Math.random().toString(36).slice(2),pn=`__reactFiber$`+fn,mn=`__reactProps$`+fn,hn=`__reactContainer$`+fn,gn=`__reactEvents$`+fn,_n=`__reactListeners$`+fn,vn=`__reactHandles$`+fn,yn=`__reactResources$`+fn,bn=`__reactMarker$`+fn,xn=`__reactLoad$`+fn;function Sn(e){delete e[pn],delete e[mn],delete e[_n],delete e[vn]}function Cn(e){var t;if(t=e[pn])return t;for(var n=e.parentNode;n;){if(t=n[hn]||n[pn]){if(n=t.alternate,t.child!==null||n!==null&&n.child!==null)for(e=ax(e);e!==null;){if(n=e[pn])return n;e=ax(e)}return t}e=n,n=e.parentNode}return null}function wn(e){if(e=e[pn]||e[hn]){var t=e.tag;if(t===5||t===6||t===13||t===31||t===26||t===27||t===3)return e}return null}function Tn(e){var t=e.tag;if(t===5||t===26||t===27||t===6)return e.stateNode;throw Error(i(33))}function En(e){var t=e[yn];return t||=e[yn]={hoistableStyles:new Map,hoistableScripts:new Map}}function er(e){e[bn]=!0}function tr(e){e[xn]=void 0}var nr=new Set,rr={};function ir(e,t){ar(e,t),ar(e+`Capture`,t)}function ar(e,t){for(rr[e]=t,e=0;e<t.length;e++)nr.add(t[e])}var or=RegExp(`^[:A-Z_a-z\\u00C0-\\u00D6\\u00D8-\\u00F6\\u00F8-\\u02FF\\u0370-\\u037D\\u037F-\\u1FFF\\u200C-\\u200D\\u2070-\\u218F\\u2C00-\\u2FEF\\u3001-\\uD7FF\\uF900-\\uFDCF\\uFDF0-\\uFFFD][:A-Z_a-z\\u00C0-\\u00D6\\u00D8-\\u00F6\\u00F8-\\u02FF\\u0370-\\u037D\\u037F-\\u1FFF\\u200C-\\u200D\\u2070-\\u218F\\u2C00-\\u2FEF\\u3001-\\uD7FF\\uF900-\\uFDCF\\uFDF0-\\uFFFD\\-.0-9\\u00B7\\u0300-\\u036F\\u203F-\\u2040]*$`),sr={},cr={};function lr(e){return Ee.call(cr,e)?!0:Ee.call(sr,e)?!1:or.test(e)?cr[e]=!0:(sr[e]=!0,!1)}var ur=!1;function dr(){var e=ur;return ur=!1,e}function fr(e,t,n){if(lr(t)){if(n===null)e.removeAttribute(t);else{switch(typeof n){case`undefined`:case`function`:case`symbol`:e.removeAttribute(t);return;case`boolean`:var r=t.toLowerCase().slice(0,5);if(r!==`data-`&&r!==`aria-`){e.removeAttribute(t);return}}e.setAttribute(t,n)}}}function pr(e,t,n){if(n===null)e.removeAttribute(t);else{switch(typeof n){case`undefined`:case`function`:case`symbol`:case`boolean`:e.removeAttribute(t);return}e.setAttribute(t,n)}}function mr(e,t,n,r){if(r===null)e.removeAttribute(n);else{switch(typeof r){case`undefined`:case`function`:case`symbol`:case`boolean`:e.removeAttribute(n);return}e.setAttributeNS(t,n,r)}}function hr(e){switch(typeof e){case`bigint`:case`boolean`:case`number`:case`string`:case`undefined`:case`object`:return e;default:return``}}function gr(e){var t=e.type;return(e=e.nodeName)&&e.toLowerCase()===`input`&&(t===`checkbox`||t===`radio`)}function _r(e,t,n){var r=Object.getOwnPropertyDescriptor(e.constructor.prototype,t);if(!e.hasOwnProperty(t)&&r!==void 0&&typeof r.get==`function`&&typeof r.set==`function`){var i=r.get,a=r.set;return Object.defineProperty(e,t,{configurable:!0,get:function(){return i.call(this)},set:function(e){n=``+e,a.call(this,e)}}),Object.defineProperty(e,t,{enumerable:r.enumerable}),{getValue:function(){return n},setValue:function(e){n=``+e},stopTracking:function(){e._valueTracker=null,delete e[t]}}}}function vr(e){if(!e._valueTracker){var t=gr(e)?`checked`:`value`;e._valueTracker=_r(e,t,``+e[t])}}function yr(e){if(!e)return!1;var t=e._valueTracker;if(!t)return!0;var n=t.getValue(),r=``;return e&&(r=gr(e)?e.checked?`true`:`false`:e.value),(e=r)!==n&&(t.setValue(e),!0)}var br=/[\n"\\]/g;function xr(e){return e.replace(br,function(e){return`\\`+e.charCodeAt(0).toString(16)+` `})}function Sr(e,t,n,r,i,a,o,s){e.name=``,o!=null&&typeof o!=`function`&&typeof o!=`symbol`&&typeof o!=`boolean`?e.type=o:e.removeAttribute(`type`),t==null?o!==`submit`&&o!==`reset`||e.removeAttribute(`value`):o===`number`?(t===0&&e.value===``||e.value!=t)&&(e.value=``+hr(t)):e.value!==``+hr(t)&&(e.value=``+hr(t)),t==null?n==null?r!=null&&e.removeAttribute(`value`):wr(e,hr(n)):o===`number`&&e.value==t?wr(e,hr(e.value)):wr(e,hr(t)),i==null&&a!=null&&(e.defaultChecked=!!a),i!=null&&(e.checked=i&&typeof i!=`function`&&typeof i!=`symbol`),s!=null&&typeof s!=`function`&&typeof s!=`symbol`&&typeof s!=`boolean`?e.name=``+hr(s):e.removeAttribute(`name`)}function Cr(e,t,n,r,i,a,o,s){if(a!=null&&typeof a!=`function`&&typeof a!=`symbol`&&typeof a!=`boolean`&&(e.type=a),t!=null||n!=null){if(!(a!==`submit`&&a!==`reset`||t!=null)){vr(e);return}n=n==null?``:``+hr(n),t=t==null?n:``+hr(t),s||t===e.value||(e.value=t),e.defaultValue=t}r??=i,r=typeof r!=`function`&&typeof r!=`symbol`&&!!r,e.checked=s?e.checked:!!r,e.defaultChecked=!!r,o!=null&&typeof o!=`function`&&typeof o!=`symbol`&&typeof o!=`boolean`&&(e.name=o),vr(e)}function wr(e,t){e.defaultValue!==``+t&&(e.defaultValue=``+t)}function Tr(e,t,n,r){if(e=e.options,t){t={};for(var i=0;i<n.length;i++)t[`$`+n[i]]=!0;for(n=0;n<e.length;n++)i=t.hasOwnProperty(`$`+e[n].value),e[n].selected!==i&&(e[n].selected=i),i&&r&&(e[n].defaultSelected=!0)}else{for(n=``+hr(n),t=null,i=0;i<e.length;i++){if(e[i].value===n){e[i].selected=!0,r&&(e[i].defaultSelected=!0);return}t!==null||e[i].disabled||(t=e[i])}t!==null&&(t.selected=!0)}}function Er(e,t,n){t!=null&&((t=``+hr(t))!==e.value&&(e.value=t),n==null)?e.defaultValue!==t&&(e.defaultValue=t):e.defaultValue=n==null?``:``+hr(n)}function ei(e,t,n,r){if(t==null){if(r!=null){if(n!=null)throw Error(i(92));if(B(r)){if(1<r.length)throw Error(i(93));r=r[0]}n=r}t=n??=``}n=hr(t),e.defaultValue=n,(r=e.textContent)===n&&r!==``&&r!==null&&(e.value=r),vr(e)}function ti(e,t){if(t){var n=e.firstChild;if(n&&n===e.lastChild&&n.nodeType===3){n.nodeValue=t;return}}e.textContent=t}var ni=new Set(`animationIterationCount aspectRatio borderImageOutset borderImageSlice borderImageWidth boxFlex boxFlexGroup boxOrdinalGroup columnCount columns flex flexGrow flexPositive flexShrink flexNegative flexOrder gridArea gridRow gridRowEnd gridRowSpan gridRowStart gridColumn gridColumnEnd gridColumnSpan gridColumnStart fontWeight lineClamp lineHeight opacity order orphans scale tabSize widows zIndex zoom fillOpacity floodOpacity stopOpacity strokeDasharray strokeDashoffset strokeMiterlimit strokeOpacity strokeWidth MozAnimationIterationCount MozBoxFlex MozBoxFlexGroup MozLineClamp msAnimationIterationCount msFlex msZoom msFlexGrow msFlexNegative msFlexOrder msFlexPositive msFlexShrink msGridColumn msGridColumnSpan msGridRow msGridRowSpan WebkitAnimationIterationCount WebkitBoxFlex WebKitBoxFlexGroup WebkitBoxOrdinalGroup WebkitColumnCount WebkitColumns WebkitFlex WebkitFlexGrow WebkitFlexPositive WebkitFlexShrink WebkitLineClamp`.split(` `));function ri(e,t,n){var r=t.indexOf(`--`)===0;n==null||typeof n==`boolean`||n===``?r?e.setProperty(t,``):t===`float`?e.cssFloat=``:e[t]=``:r?e.setProperty(t,n):typeof n!=`number`||n===0||ni.has(t)?t===`float`?e.cssFloat=n:e[t]=(``+n).trim():e[t]=n+`px`}function ii(e,t,n){if(t!=null&&typeof t!=`object`)throw Error(i(62));if(e=e.style,n!=null){for(var r in n)!n.hasOwnProperty(r)||t!=null&&t.hasOwnProperty(r)||(r.indexOf(`--`)===0?e.setProperty(r,``):r===`float`?e.cssFloat=``:e[r]=``,ur=!0);for(var a in t)r=t[a],t.hasOwnProperty(a)&&n[a]!==r&&(ri(e,a,r),ur=!0)}else for(var o in t)t.hasOwnProperty(o)&&ri(e,o,t[o])}function ai(e){if(e.indexOf(`-`)===-1)return!1;switch(e){case`annotation-xml`:case`color-profile`:case`font-face`:case`font-face-src`:case`font-face-uri`:case`font-face-format`:case`font-face-name`:case`missing-glyph`:return!1;default:return!0}}var oi=new Map([[`acceptCharset`,`accept-charset`],[`htmlFor`,`for`],[`httpEquiv`,`http-equiv`],[`crossOrigin`,`crossorigin`],[`accentHeight`,`accent-height`],[`alignmentBaseline`,`alignment-baseline`],[`arabicForm`,`arabic-form`],[`baselineShift`,`baseline-shift`],[`capHeight`,`cap-height`],[`clipPath`,`clip-path`],[`clipRule`,`clip-rule`],[`colorInterpolation`,`color-interpolation`],[`colorInterpolationFilters`,`color-interpolation-filters`],[`colorProfile`,`color-profile`],[`colorRendering`,`color-rendering`],[`dominantBaseline`,`dominant-baseline`],[`enableBackground`,`enable-background`],[`fillOpacity`,`fill-opacity`],[`fillRule`,`fill-rule`],[`floodColor`,`flood-color`],[`floodOpacity`,`flood-opacity`],[`fontFamily`,`font-family`],[`fontSize`,`font-size`],[`fontSizeAdjust`,`font-size-adjust`],[`fontStretch`,`font-stretch`],[`fontStyle`,`font-style`],[`fontVariant`,`font-variant`],[`fontWeight`,`font-weight`],[`glyphName`,`glyph-name`],[`glyphOrientationHorizontal`,`glyph-orientation-horizontal`],[`glyphOrientationVertical`,`glyph-orientation-vertical`],[`horizAdvX`,`horiz-adv-x`],[`horizOriginX`,`horiz-origin-x`],[`imageRendering`,`image-rendering`],[`letterSpacing`,`letter-spacing`],[`lightingColor`,`lighting-color`],[`markerEnd`,`marker-end`],[`markerMid`,`marker-mid`],[`markerStart`,`marker-start`],[`maskType`,`mask-type`],[`overlinePosition`,`overline-position`],[`overlineThickness`,`overline-thickness`],[`paintOrder`,`paint-order`],[`panose-1`,`panose-1`],[`pointerEvents`,`pointer-events`],[`renderingIntent`,`rendering-intent`],[`shapeRendering`,`shape-rendering`],[`stopColor`,`stop-color`],[`stopOpacity`,`stop-opacity`],[`strikethroughPosition`,`strikethrough-position`],[`strikethroughThickness`,`strikethrough-thickness`],[`strokeDasharray`,`stroke-dasharray`],[`strokeDashoffset`,`stroke-dashoffset`],[`strokeLinecap`,`stroke-linecap`],[`strokeLinejoin`,`stroke-linejoin`],[`strokeMiterlimit`,`stroke-miterlimit`],[`strokeOpacity`,`stroke-opacity`],[`strokeWidth`,`stroke-width`],[`textAnchor`,`text-anchor`],[`textDecoration`,`text-decoration`],[`textRendering`,`text-rendering`],[`transformOrigin`,`transform-origin`],[`underlinePosition`,`underline-position`],[`underlineThickness`,`underline-thickness`],[`unicodeBidi`,`unicode-bidi`],[`unicodeRange`,`unicode-range`],[`unitsPerEm`,`units-per-em`],[`vAlphabetic`,`v-alphabetic`],[`vHanging`,`v-hanging`],[`vIdeographic`,`v-ideographic`],[`vMathematical`,`v-mathematical`],[`vectorEffect`,`vector-effect`],[`vertAdvY`,`vert-adv-y`],[`vertOriginX`,`vert-origin-x`],[`vertOriginY`,`vert-origin-y`],[`wordSpacing`,`word-spacing`],[`writingMode`,`writing-mode`],[`xmlnsXlink`,`xmlns:xlink`],[`xHeight`,`x-height`]]),si=/^[\u0000-\u001F ]*j[\r\n\t]*a[\r\n\t]*v[\r\n\t]*a[\r\n\t]*s[\r\n\t]*c[\r\n\t]*r[\r\n\t]*i[\r\n\t]*p[\r\n\t]*t[\r\n\t]*:/i;function ci(e){return si.test(``+e)?`javascript:throw new Error('React has blocked a javascript: URL as a security precaution.')`:e}function li(){}var ui=null;function di(e){return(e=e.target||e.srcElement||window).correspondingUseElement&&(e=e.correspondingUseElement),e.nodeType===3?e.parentNode:e}var q=null,fi=null;function pi(e){var t=wn(e);if(t&&(e=t.stateNode)){var n=e[mn]||null;switch(e=t.stateNode,t.type){case`input`:if(Sr(e,n.value,n.defaultValue,n.defaultValue,n.checked,n.defaultChecked,n.type,n.name),t=n.name,n.type===`radio`&&t!=null){for(n=e;n.parentNode;)n=n.parentNode;for(n=n.querySelectorAll(`input[name="`+xr(``+t)+`"][type="radio"]`),t=0;t<n.length;t++){var r=n[t];if(r!==e&&r.form===e.form){var a=r[mn]||null;if(!a)throw Error(i(90));Sr(r,a.value,a.defaultValue,a.defaultValue,a.checked,a.defaultChecked,a.type,a.name)}}for(t=0;t<n.length;t++)(r=n[t]).form===e.form&&yr(r)}break;case`textarea`:Er(e,n.value,n.defaultValue);break;case`select`:(t=n.value)!=null&&Tr(e,!!n.multiple,t,!1)}}}var mi=!1;function hi(e,t,n){if(mi)return e(t,n);mi=!0;try{return e(t)}finally{if(mi=!1,(q!==null||fi!==null)&&(s4(),q&&(t=q,e=fi,fi=q=null,pi(t),e)))for(t=0;t<e.length;t++)pi(e[t])}}function gi(e,t){var n=e.stateNode;if(n===null)return null;var r=n[mn]||null;if(r===null)return null;switch(n=r[t],t){case`onClick`:case`onClickCapture`:case`onDoubleClick`:case`onDoubleClickCapture`:case`onMouseDown`:case`onMouseDownCapture`:case`onMouseMove`:case`onMouseMoveCapture`:case`onMouseUp`:case`onMouseUpCapture`:case`onMouseEnter`:(r=!r.disabled)||(e=e.type,r=e!==`button`&&e!==`input`&&e!==`select`&&e!==`textarea`),e=!r;break;default:e=!1}if(e)return null;if(n&&typeof n!=`function`)throw Error(i(231,t,typeof n));return n}var _i=typeof window<`u`&&window.document!==void 0&&window.document.createElement!==void 0,vi=!1;if(_i)try{var yi={};Object.defineProperty(yi,"passive",{get:function(){vi=!0}}),window.addEventListener(`test`,yi,yi),window.removeEventListener(`test`,yi,yi)}catch{vi=!1}var bi=null,xi=null,Si=null;function Ci(){if(Si)return Si;var e,t=xi,n=t.length,r,i=`value`in bi?bi.value:bi.textContent,a=i.length;for(e=0;e<n&&t[e]===i[e];e++);var o=n-e;for(r=1;r<=o&&t[n-r]===i[a-r];r++);return Si=i.slice(e,1<r?1-r:void 0)}function wi(e){var t=e.keyCode;return`charCode`in e?(e=e.charCode)===0&&t===13&&(e=13):e=t,e===10&&(e=13),32<=e||e===13?e:0}function Ti(){return!0}function Ei(){return!1}function ea(e){function t(t,n,r,i,a){for(var o in this._reactName=t,this._targetInst=r,this.type=n,this.nativeEvent=i,this.target=a,this.currentTarget=null,e)e.hasOwnProperty(o)&&(t=e[o],this[o]=t?t(i):i[o]);return this.isDefaultPrevented=(i.defaultPrevented==null?!1===i.returnValue:i.defaultPrevented)?Ti:Ei,this.isPropagationStopped=Ei,this}return E(t.prototype,{preventDefault:function(){this.defaultPrevented=!0;var e=this.nativeEvent;e&&(e.preventDefault?e.preventDefault():typeof e.returnValue!=`unknown`&&(e.returnValue=!1),this.isDefaultPrevented=Ti)},stopPropagation:function(){var e=this.nativeEvent;e&&(e.stopPropagation?e.stopPropagation():typeof e.cancelBubble!=`unknown`&&(e.cancelBubble=!0),this.isPropagationStopped=Ti)},persist:function(){},isPersistent:Ti}),t}var ta={eventPhase:0,bubbles:0,cancelable:0,timeStamp:function(e){return e.timeStamp||Date.now()},defaultPrevented:0,isTrusted:0},na=ea(ta),ra=E({},ta,{view:0,detail:0}),ia=ea(ra),aa,oa,sa,ca=E({},ra,{screenX:0,screenY:0,clientX:0,clientY:0,pageX:0,pageY:0,ctrlKey:0,shiftKey:0,altKey:0,metaKey:0,getModifierState:ya,button:0,buttons:0,relatedTarget:function(e){return e.relatedTarget===void 0?e.fromElement===e.srcElement?e.toElement:e.fromElement:e.relatedTarget},movementX:function(e){return`movementX`in e?e.movementX:(e!==sa&&(sa&&e.type===`mousemove`?(aa=e.screenX-sa.screenX,oa=e.screenY-sa.screenY):oa=aa=0,sa=e),aa)},movementY:function(e){return`movementY`in e?e.movementY:oa}}),la=ea(ca),ua=ea(E({},ca,{dataTransfer:0})),da=ea(E({},ra,{relatedTarget:0})),fa=ea(E({},ta,{animationName:0,elapsedTime:0,pseudoElement:0})),pa=ea(E({},ta,{clipboardData:function(e){return`clipboardData`in e?e.clipboardData:window.clipboardData}})),ma=ea(E({},ta,{data:0})),ha={Esc:`Escape`,Spacebar:` `,Left:`ArrowLeft`,Up:`ArrowUp`,Right:`ArrowRight`,Down:`ArrowDown`,Del:`Delete`,Win:`OS`,Menu:`ContextMenu`,Apps:`ContextMenu`,Scroll:`ScrollLock`,MozPrintableKey:`Unidentified`},ga={8:`Backspace`,9:`Tab`,12:`Clear`,13:`Enter`,16:`Shift`,17:`Control`,18:`Alt`,19:`Pause`,20:`CapsLock`,27:`Escape`,32:` `,33:`PageUp`,34:`PageDown`,35:`End`,36:`Home`,37:`ArrowLeft`,38:`ArrowUp`,39:`ArrowRight`,40:`ArrowDown`,45:`Insert`,46:`Delete`,112:`F1`,113:`F2`,114:`F3`,115:`F4`,116:`F5`,117:`F6`,118:`F7`,119:`F8`,120:`F9`,121:`F10`,122:`F11`,123:`F12`,144:`NumLock`,145:`ScrollLock`,224:`Meta`},_a={Alt:`altKey`,Control:`ctrlKey`,Meta:`metaKey`,Shift:`shiftKey`};function va(e){var t=this.nativeEvent;return t.getModifierState?t.getModifierState(e):(e=_a[e])?!!t[e]:!1}function ya(){return va}var ba=ea(E({},ra,{key:function(e){if(e.key){var t=ha[e.key]||e.key;if(t!==`Unidentified`)return t}return e.type===`keypress`?(e=wi(e))===13?`Enter`:String.fromCharCode(e):e.type===`keydown`||e.type===`keyup`?ga[e.keyCode]||`Unidentified`:``},code:0,location:0,ctrlKey:0,shiftKey:0,altKey:0,metaKey:0,repeat:0,locale:0,getModifierState:ya,charCode:function(e){return e.type===`keypress`?wi(e):0},keyCode:function(e){return e.type===`keydown`||e.type===`keyup`?e.keyCode:0},which:function(e){return e.type===`keypress`?wi(e):e.type===`keydown`||e.type===`keyup`?e.keyCode:0}})),xa=ea(E({},ca,{pointerId:0,width:0,height:0,pressure:0,tangentialPressure:0,tiltX:0,tiltY:0,twist:0,pointerType:0,isPrimary:0})),Sa=ea(E({},ta,{submitter:0})),Ca=ea(E({},ra,{touches:0,targetTouches:0,changedTouches:0,altKey:0,metaKey:0,ctrlKey:0,shiftKey:0,getModifierState:ya})),wa=ea(E({},ta,{propertyName:0,elapsedTime:0,pseudoElement:0})),Ta=ea(E({},ca,{deltaX:function(e){return`deltaX`in e?e.deltaX:`wheelDeltaX`in e?-e.wheelDeltaX:0},deltaY:function(e){return`deltaY`in e?e.deltaY:`wheelDeltaY`in e?-e.wheelDeltaY:`wheelDelta`in e?-e.wheelDelta:0},deltaZ:0,deltaMode:0})),Ea=ea(E({},ta,{newState:0,oldState:0,source:0})),eo=[9,13,27,32],to=_i&&`CompositionEvent`in window,no=null;_i&&`documentMode`in document&&(no=document.documentMode);var ro=_i&&`TextEvent`in window&&!no,io=_i&&(!to||no&&8<no&&11>=no),ao=` `,oo=!1;function so(e,t){switch(e){case`keyup`:return eo.indexOf(t.keyCode)!==-1;case`keydown`:return t.keyCode!==229;case`keypress`:case`mousedown`:case`focusout`:return!0;default:return!1}}function co(e){return typeof(e=e.detail)==`object`&&`data`in e?e.data:null}var lo=!1;function uo(e,t){switch(e){case`compositionend`:return co(t);case`keypress`:return t.which===32?(oo=!0,ao):null;case`textInput`:return(e=t.data)===ao&&oo?null:e;default:return null}}function fo(e,t){if(lo)return e===`compositionend`||!to&&so(e,t)?(e=Ci(),Si=xi=bi=null,lo=!1,e):null;switch(e){case`paste`:return null;case`keypress`:if(!(t.ctrlKey||t.altKey||t.metaKey)||t.ctrlKey&&t.altKey){if(t.char&&1<t.char.length)return t.char;if(t.which)return String.fromCharCode(t.which)}return null;case`compositionend`:return io&&t.locale!==`ko`?null:t.data;default:return null}}var po={color:!0,date:!0,datetime:!0,"datetime-local":!0,email:!0,month:!0,number:!0,password:!0,range:!0,search:!0,tel:!0,text:!0,time:!0,url:!0,week:!0};function mo(e){var t=e&&e.nodeName&&e.nodeName.toLowerCase();return t===`input`?!!po[e.type]:t===`textarea`}function ho(e,t,n,r){q?fi?fi.push(r):fi=[r]:q=r,t=m6(t,`onChange`),0<t.length&&(n=new na(`onChange`,`change`,null,n,r),e.push({event:n,listeners:t}))}var go=null,J=null;function _o(e){s6(e,0)}function vo(e){if(yr(Tn(e)))return e}function yo(e,t){if(e===`change`)return t}var bo=!1;if(_i){var Y;if(_i){var xo=`oninput`in document;if(!xo){var So=document.createElement(`div`);So.setAttribute(`oninput`,`return;`),xo=typeof So.oninput==`function`}Y=xo}else Y=!1;bo=Y&&(!document.documentMode||9<document.documentMode)}function Co(){go&&(go.detachEvent(`onpropertychange`,wo),J=go=null)}function wo(e){if(e.propertyName===`value`&&vo(J)){var t=[];ho(t,J,e,di(e)),hi(_o,t)}}function To(e,t,n){e===`focusin`?(Co(),go=t,J=n,go.attachEvent(`onpropertychange`,wo)):e===`focusout`&&Co()}function Eo(e){if(e===`selectionchange`||e===`keyup`||e===`keydown`)return vo(J)}function es(e,t){if(e===`click`)return vo(t)}function ts(e,t){if(e===`input`||e===`change`)return vo(t)}var ns=typeof Object.is==`function`?Object.is:function(e,t){return e===t&&(e!==0||1/e==1/t)||e!==e&&t!==t};function rs(e,t){if(ns(e,t))return!0;if(typeof e!=`object`||!e||typeof t!=`object`||!t)return!1;var n=Object.keys(e),r=Object.keys(t);if(n.length!==r.length)return!1;for(r=0;r<n.length;r++){var i=n[r];if(!Ee.call(t,i)||!ns(e[i],t[i]))return!1}return!0}function is(e){if((e||=typeof document<`u`?document:void 0)===void 0)return null;try{return e.activeElement||e.body}catch{return e.body}}function as(e){for(;e&&e.firstChild;)e=e.firstChild;return e}function os(e,t){var n=as(e);e=0;for(var r;n;){if(n.nodeType===3){if(r=e+n.textContent.length,e<=t&&r>=t)return{node:n,offset:t-e};e=r}e:{for(;n;){if(n.nextSibling){n=n.nextSibling;break e}n=n.parentNode}n=void 0}n=as(n)}}function ss(e,t){return e&&t?e===t?!0:e&&e.nodeType===3?!1:t&&t.nodeType===3?ss(e,t.parentNode):`contains`in e?e.contains(t):e.compareDocumentPosition?!!(e.compareDocumentPosition(t)&16):!1:!1}function cs(e){e=e!=null&&e.ownerDocument!=null&&e.ownerDocument.defaultView!=null?e.ownerDocument.defaultView:window;for(var t=is(e.document);t instanceof e.HTMLIFrameElement;){try{var n=typeof t.contentWindow.location.href==`string`}catch{n=!1}if(n)e=t.contentWindow;else break;t=is(e.document)}return t}function ls(e){var t=e&&e.nodeName&&e.nodeName.toLowerCase();return t&&(t===`input`&&(e.type===`text`||e.type===`search`||e.type===`tel`||e.type===`url`||e.type===`password`)||t===`textarea`||e.contentEditable===`true`)}var us=_i&&`documentMode`in document&&11>=document.documentMode,ds=null,fs=null,ps=null,ms=!1;function hs(e,t,n){var r=n.window===n?n.document:n.nodeType===9?n:n.ownerDocument;ms||ds==null||ds!==is(r)||(r=ds,`selectionStart`in r&&ls(r)?r={start:r.selectionStart,end:r.selectionEnd}:(r=(r.ownerDocument&&r.ownerDocument.defaultView||window).getSelection(),r={anchorNode:r.anchorNode,anchorOffset:r.anchorOffset,focusNode:r.focusNode,focusOffset:r.focusOffset}),ps&&rs(ps,r)||(ps=r,r=m6(fs,`onSelect`),0<r.length&&(t=new na(`onSelect`,`select`,null,t,n),e.push({event:t,listeners:r}),t.target=ds)))}function gs(e,t){var n={};return n[e.toLowerCase()]=t.toLowerCase(),n[`Webkit`+e]=`webkit`+t,n[`Moz`+e]=`moz`+t,n}var _s={animationend:gs(`Animation`,`AnimationEnd`),animationiteration:gs(`Animation`,`AnimationIteration`),animationstart:gs(`Animation`,`AnimationStart`),transitionrun:gs(`Transition`,`TransitionRun`),transitionstart:gs(`Transition`,`TransitionStart`),transitioncancel:gs(`Transition`,`TransitionCancel`),transitionend:gs(`Transition`,`TransitionEnd`)},vs={},ys={};_i&&(ys=document.createElement(`div`).style,`AnimationEvent`in window||(delete _s.animationend.animation,delete _s.animationiteration.animation,delete _s.animationstart.animation),`TransitionEvent`in window||delete _s.transitionend.transition);function bs(e){if(vs[e])return vs[e];if(!_s[e])return e;var t=_s[e],n;for(n in t)if(t.hasOwnProperty(n)&&n in ys)return vs[e]=t[n];return e}var xs=bs(`animationend`),Ss=bs(`animationiteration`),Cs=bs(`animationstart`),ws=bs(`transitionrun`),Ts=bs(`transitionstart`),Es=bs(`transitioncancel`),ec=bs(`transitionend`),tc=new Map,nc=`abort auxClick beforeToggle cancel canPlay canPlayThrough click close contextMenu copy cut drag dragEnd dragEnter dragExit dragLeave dragOver dragStart drop durationChange emptied encrypted ended error fullscreenChange fullscreenError gotPointerCapture input invalid keyDown keyPress keyUp load loadedData loadedMetadata loadStart lostPointerCapture mouseDown mouseMove mouseOut mouseOver mouseUp paste pause play playing pointerCancel pointerDown pointerMove pointerOut pointerOver pointerUp progress rateChange reset resize seeked seeking stalled submit suspend timeUpdate touchCancel touchEnd touchStart volumeChange scroll toggle touchMove waiting wheel`.split(` `);nc.push(`scrollEnd`);function rc(e,t){tc.set(e,t),ir(t,[e])}var ic=0;function ac(e,t){if(e.name!=null&&e.name!==`auto`)return e.name;if(t.autoName!==null)return t.autoName;e=h2.identifierPrefix;var n=ic++;return e=`_`+e+`t_`+n.toString(32)+`_`,t.autoName=e}function oc(e){if(e==null||typeof e==`string`)return e;var t=null,n=C2;if(n!==null)for(var r=0;r<n.length;r++){var i=e[n[r]];if(i!=null){if(i===`none`)return`none`;t=t==null?i:t+(` `+i)}}return t??e.default}function sc(e,t){return e=oc(e),(t=oc(t))==null?e===`auto`?null:e:t===`auto`?null:t}var cc=typeof reportError==`function`?reportError:function(e){if(typeof window==`object`&&typeof window.ErrorEvent==`function`){var t=new window.ErrorEvent(`error`,{bubbles:!0,cancelable:!0,message:typeof e==`object`&&e&&typeof e.message==`string`?String(e.message):String(e),error:e});if(!window.dispatchEvent(t))return}else if(typeof process==`object`&&typeof process.emit==`function`){process.emit(`uncaughtException`,e);return}console.error(e)},lc=[],uc=0,dc=0;function fc(){for(var e=uc,t=dc=uc=0;t<e;){var n=lc[t];lc[t++]=null;var r=lc[t];lc[t++]=null;var i=lc[t];lc[t++]=null;var a=lc[t];if(lc[t++]=null,r!==null&&i!==null){var o=r.pending;o===null?i.next=i:(i.next=o.next,o.next=i),r.pending=i}a!==0&&gc(n,i,a)}}function pc(e,t,n,r){lc[uc++]=e,lc[uc++]=t,lc[uc++]=n,lc[uc++]=r,dc|=r,e.lanes|=r,(e=e.alternate)!==null&&(e.lanes|=r)}function mc(e,t,n,r){return pc(e,t,n,r),_c(e)}function hc(e,t){return pc(e,null,null,t),_c(e)}function gc(e,t,n){e.lanes|=n;var r=e.alternate;r!==null&&(r.lanes|=n);for(var i=!1,a=e.return;a!==null;)a.childLanes|=n,(r=a.alternate)!==null&&(r.childLanes|=n),a.tag===22&&((e=a.stateNode)===null||e._visibility&1||(i=!0)),e=a,a=a.return;return e.tag===3?(a=e.stateNode,i&&t!==null&&(i=31-gt(n),e=a.hiddenUpdates,(r=e[i])===null?e[i]=[t]:r.push(t),t.lane=n|536870912),a):null}function _c(e){if(50<w2)throw w2=0,T2=null,Error(i(185));for(var t=e.return;t!==null;)e=t,t=e.return;return e.tag===3?e.stateNode:null}var vc={};function yc(e,t,n,r){this.tag=e,this.key=n,this.sibling=this.child=this.return=this.stateNode=this.type=this.elementType=null,this.index=0,this.refCleanup=this.ref=null,this.pendingProps=t,this.dependencies=this.memoizedState=this.updateQueue=this.memoizedProps=null,this.mode=r,this.subtreeFlags=this.flags=0,this.deletions=null,this.childLanes=this.lanes=0,this.alternate=null}function bc(e,t,n,r){return new yc(e,t,n,r)}function xc(e){return!(!(e=e.prototype)||!e.isReactComponent)}function Sc(e,t){var n=e.alternate;return n===null?(n=bc(e.tag,t,e.key,e.mode),n.elementType=e.elementType,n.type=e.type,n.stateNode=e.stateNode,n.alternate=e,e.alternate=n):(n.pendingProps=t,n.type=e.type,n.flags=0,n.subtreeFlags=0,n.deletions=null),n.flags=e.flags&0x47f00000,n.childLanes=e.childLanes,n.lanes=e.lanes,n.child=e.child,n.memoizedProps=e.memoizedProps,n.memoizedState=e.memoizedState,n.updateQueue=e.updateQueue,t=e.dependencies,n.dependencies=t===null?null:{lanes:t.lanes,firstContext:t.firstContext},n.sibling=e.sibling,n.index=e.index,n.ref=e.ref,n.refCleanup=e.refCleanup,n}function Cc(e,t){e.flags&=0x47f00002;var n=e.alternate;return n===null?(e.childLanes=0,e.lanes=t,e.child=null,e.subtreeFlags=0,e.memoizedProps=null,e.memoizedState=null,e.updateQueue=null,e.dependencies=null,e.stateNode=null):(e.childLanes=n.childLanes,e.lanes=n.lanes,e.child=n.child,e.subtreeFlags=0,e.deletions=null,e.memoizedProps=n.memoizedProps,e.memoizedState=n.memoizedState,e.updateQueue=n.updateQueue,e.type=n.type,t=n.dependencies,e.dependencies=t===null?null:{lanes:t.lanes,firstContext:t.firstContext}),e}function wc(e,t,n,r,a,o){var s=0;if(typeof(r=e)==`function`)xc(r)&&(s=1);else if(typeof r==`string`)s=r5(e,n,fe.current)?26:e===`html`||e===`head`||e===`body`?27:5;else e:switch(r){case L:return e=bc(31,n,t,a),e.elementType=L,e.lanes=o,e;case A:return Tc(n.children,a,o,t);case j:s=8,a|=24;break;case M:return e=bc(12,n,t,a|2),e.elementType=M,e.lanes=o,e;case te:return e=bc(13,n,t,a),e.elementType=te,e.lanes=o,e;case F:return e=bc(19,n,t,a),e.elementType=F,e.lanes=o,e;case re:case R:return e=a|32,e=bc(30,n,t,e),e.elementType=R,e.lanes=o,e.stateNode={autoName:null,paired:null,clones:null,ref:null},e;default:if(typeof r==`object`&&r)switch(r.$$typeof){case P:s=10;break e;case N:s=9;break e;case ee:s=11;break e;case ne:s=14;break e;case I:s=16,r=null;break e}s=29,n=Error(i(130,e===null?`null`:typeof e,``)),r=null}return t=bc(s,n,t,a),t.elementType=e,t.type=r,t.lanes=o,t}function Tc(e,t,n,r){return e=bc(7,e,r,t),e.lanes=n,e}function Ec(e,t,n){return e=bc(6,e,null,t),e.lanes=n,e}function el(e){var t=bc(18,null,null,0);return t.stateNode=e,t}function tl(e,t,n){return t=bc(4,e.children===null?[]:e.children,e.key,t),t.lanes=n,t.stateNode={containerInfo:e.containerInfo,pendingChildren:null,implementation:e.implementation},t}var nl=new WeakMap;function rl(e,t){if(typeof e==`object`&&e){var n=nl.get(e);return n===void 0?(t={value:e,source:t,stack:Te(t)},nl.set(e,t),t):n}return{value:e,source:t,stack:Te(t)}}var il=[],al=0,ol=null,sl=0,cl=[],ll=0,ul=null,dl=1,fl=``;function pl(e,t){il[al++]=sl,il[al++]=ol,ol=e,sl=t}function ml(e,t,n){cl[ll++]=dl,cl[ll++]=fl,cl[ll++]=ul,ul=e;var r=dl;e=fl;var i=32-gt(r)-1;r&=~(1<<i),n+=1;var a=32-gt(t)+i;if(30<a){var o=i-i%5;a=(r&(1<<o)-1).toString(32),r>>=o,i-=o,dl=1<<32-gt(t)+i|n<<i|r,fl=a+e}else dl=1<<a|n<<i|r,fl=e}function hl(e){e.return!==null&&(pl(e,1),ml(e,1,0))}function gl(e){for(;e===ol;)ol=il[--al],il[al]=null,sl=il[--al],il[al]=null;for(;e===ul;)ul=cl[--ll],cl[ll]=null,fl=cl[--ll],cl[ll]=null,dl=cl[--ll],cl[ll]=null}function _l(e,t){cl[ll++]=dl,cl[ll++]=fl,cl[ll++]=ul,dl=t.id,fl=t.overflow,ul=e}var vl=null,yl=null,X=!1,bl=null,xl=!1,Sl=Error(i(519));function Cl(e){throw Z(rl(Error(i(418,1<arguments.length&&arguments[1]!==void 0&&arguments[1]?`text`:`HTML`,``)),e)),Sl}function wl(e){var t=e.stateNode,n=e.type,r=e.memoizedProps;switch(t[pn]=e,t[mn]=r,n){case`dialog`:$(`cancel`,t),$(`close`,t);break;case`iframe`:case`object`:case`embed`:$(`load`,t);break;case`video`:case`audio`:for(n=0;n<a6.length;n++)$(a6[n],t);break;case`source`:$(`error`,t);break;case`img`:case`image`:case`link`:$(`error`,t),$(`load`,t);break;case`details`:$(`toggle`,t);break;case`input`:$(`invalid`,t),Cr(t,r.value,r.defaultValue,r.checked,r.defaultChecked,r.type,r.name,!0);break;case`select`:$(`invalid`,t);break;case`textarea`:$(`invalid`,t),ei(t,r.value,r.defaultValue,r.children)}typeof(n=r.children)!=`string`&&typeof n!=`number`&&typeof n!=`bigint`||t.textContent===``+n||!0===r.suppressHydrationWarning||b6(t.textContent,n)?(r.popover!=null&&($(`beforetoggle`,t),$(`toggle`,t)),r.onScroll!=null&&$(`scroll`,t),r.onScrollEnd!=null&&$(`scrollend`,t),r.onClick!=null&&(t.onclick=li),t=!0):t=!1,t||Cl(e,!0)}function Tl(e){for(vl=e.return;vl;)switch(vl.tag){case 5:case 31:case 13:xl=!1;return;case 27:case 3:xl=!0;return;default:vl=vl.return}}function El(e){if(e!==vl)return!1;if(!X)return Tl(e),X=!0,!1;var t=e.tag,n;if((n=t!==3&&t!==27)&&((n=t===5)&&(n=e.type,n=n===`form`||n===`button`||sb(e.type,e.memoizedProps)),n=!n),n&&yl&&Cl(e),Tl(e),t===13){if(e=e.memoizedState,!(e=e===null?null:e.dehydrated))throw Error(i(317));yl=ix(e)}else if(t===31){if(e=e.memoizedState,!(e=e===null?null:e.dehydrated))throw Error(i(317));yl=ix(e)}else t===27?(t=yl,hb(e.type)?(e=rx,rx=null,yl=e):yl=t):yl=vl?nx(e.stateNode.nextSibling):null;return!0}function eu(){yl=vl=null,X=!1}function tu(){var e=bl;return e!==null&&(s2===null?s2=e:s2.push.apply(s2,e),bl=null),e}function Z(e){bl===null?bl=[e]:bl.push(e)}var nu=de(null),ru=null,iu=null;function au(e,t,n){G(nu,t._currentValue),t._currentValue=n}function ou(e){e._currentValue=nu.current,W(nu)}function su(e,t,n){for(;e!==null;){var r=e.alternate;if((e.childLanes&t)===t?r!==null&&(r.childLanes&t)!==t&&(r.childLanes|=t):(e.childLanes|=t,r!==null&&(r.childLanes|=t)),e===n)break;e=e.return}}function cu(e,t,n,r){var a=e.child;for(a!==null&&(a.return=e);a!==null;){var o=a.dependencies;if(o!==null){var s=a.child;o=o.firstContext;e:for(;o!==null;){var c=o;o=a;for(var l=0;l<t.length;l++)if(c.context===t[l]){o.lanes|=n,(c=o.alternate)!==null&&(c.lanes|=n),su(o.return,n,e),r||(s=null);break e}o=c.next}}else if(a.tag===18){if((s=a.return)===null)throw Error(i(341));s.lanes|=n,(o=s.alternate)!==null&&(o.lanes|=n),su(s,n,e),s=null}else a.tag===13&&a.memoizedState!==null&&a.memoizedState.dehydrated===null?(a.lanes|=n,(s=a.alternate)!==null&&(s.lanes|=n),su(a.return,n,e),s=a.child,s=s===null?null:s.sibling):s=a.child;if(s!==null)s.return=a;else for(s=a;s!==null;){if(s===e){s=null;break}if((a=s.sibling)!==null){a.return=s.return,s=a;break}s=s.return}a=s}}function lu(e,t,n,r){e=null;for(var a=t,o=!1;a!==null;){if(!o){if(a.flags&524288)o=!0;else if(a.flags&262144)break}if(a.tag===10){var s=a.alternate;if(s===null)throw Error(i(387));if((s=s.memoizedProps)!==null){var c=a.type;ns(a.pendingProps.value,s.value)||(e===null?e=[c]:e.push(c))}}else if(a===K.current){if((s=a.alternate)===null)throw Error(i(387));s.memoizedState.memoizedState!==a.memoizedState.memoizedState&&(e===null?e=[_5]:e.push(_5))}a=a.return}return e!==null&&cu(t,e,n,r),t.flags|=262144,e!==null}function uu(e){for(e=e.firstContext;e!==null;){if(!ns(e.context._currentValue,e.memoizedValue))return!0;e=e.next}return!1}function du(e){ru=e,iu=null,(e=e.dependencies)!==null&&(e.firstContext=null)}function fu(e){return mu(ru,e)}function pu(e,t){return ru===null&&du(e),mu(e,t)}function mu(e,t){var n=t._currentValue;if(t={context:t,memoizedValue:n,next:null},iu===null){if(e===null)throw Error(i(308));iu=t,e.dependencies={lanes:0,firstContext:t},e.flags|=524288}else iu=iu.next=t;return n}var hu=typeof AbortController<`u`?AbortController:function(){var e=[],t=this.signal={aborted:!1,addEventListener:function(t,n){e.push(n)}};this.abort=function(){t.aborted=!0,e.forEach(function(e){return e()})}},gu=t.unstable_scheduleCallback,_u=t.unstable_NormalPriority,vu={$$typeof:P,Consumer:null,Provider:null,_currentValue:null,_currentValue2:null,_threadCount:0};function yu(){return{controller:new hu,data:new Map,refCount:0}}function bu(e){e.refCount--,e.refCount===0&&gu(_u,function(){e.controller.abort()})}function xu(e,t){if(e.pendingLanes&4194048){var n=e.transitionTypes;for(n===null&&(n=e.transitionTypes=[]),e=0;e<t.length;e++){var r=t[e];n.indexOf(r)===-1&&n.push(r)}}}var Su=null,Cu=null,wu=0,Tu=0,Eu=null;function ed(e,t){if(Cu===null){var n=Cu=[];wu=0,Tu=e6(),Eu={status:`pending`,value:void 0,then:function(e){n.push(e)}}}return wu++,t.then(td,td),t}function td(){if(--wu===0&&(Su=null,Cu!==null)){Eu!==null&&(Eu.status=`fulfilled`);var e=Cu;Cu=null,Tu=0,Eu=null;for(var t=0;t<e.length;t++)(0,e[t])()}}function nd(e,t){var n=[],r={status:`pending`,value:null,reason:null,then:function(e){n.push(e)}};return e.then(function(){r.status=`fulfilled`,r.value=t;for(var e=0;e<n.length;e++)(0,n[e])(t)},function(e){for(r.status=`rejected`,r.reason=e,e=0;e<n.length;e++)(0,n[e])(void 0)}),r}var rd=V.S;V.S=function(e,t){if(u2=it(),typeof t==`object`&&t&&typeof t.then==`function`&&ed(e,t),Su!==null)for(var n=m3;n!==null;)xu(n,Su),n=n.next;if((n=e.types)!==null){for(var r=m3;r!==null;)xu(r,n),r=r.next;if(Tu!==0){(r=Su)===null&&(r=Su=[]);for(var i=0;i<n.length;i++){var a=n[i];r.indexOf(a)===-1&&r.push(a)}}}rd!==null&&rd(e,t)};var id=de(null);function ad(){var e=id.current;return e===null?vy.pooledCache:e}function od(e,t){t===null?G(id,id.current):G(id,t.pool)}function sd(){var e=ad();return e===null?null:{parent:vu._currentValue,pool:e}}var cd=Error(i(460)),ld=Error(i(474)),ud=Error(i(542)),dd={then:function(){}};function fd(e){return(e=e.status)===`fulfilled`||e===`rejected`}function pd(e,t,n){switch((n=e[n])===void 0?e.push(t):n!==t&&(t.then(li,li),t=n),t.status){case`fulfilled`:return t.value;case`rejected`:throw e=t.reason,_d(e),e===void 0&&!(`reason`in t)?Error(i(600)):e;default:if(typeof t.status==`string`)t.then(li,li);else{if((e=vy)!==null&&100<e.shellSuspendCounter)throw Error(i(482));e=t,e.status=`pending`,e.then(function(e){if(t.status===`pending`){var n=t;n.status=`fulfilled`,n.value=e}},function(e){if(t.status===`pending`){var n=t;n.status=`rejected`,n.reason=e}})}switch(t.status){case`fulfilled`:return t.value;case`rejected`:throw e=t.reason,_d(e),e}throw hd=t,cd}}function md(e){try{return(0,e._init)(e._payload)}catch(e){throw typeof e==`object`&&e&&typeof e.then==`function`?(hd=e,cd):e}}var hd=null;function gd(){if(hd===null)throw Error(i(459));var e=hd;return hd=null,e}function _d(e){if(e===cd||e===ud)throw Error(i(483))}var vd=null,yd=0;function bd(e){var t=yd;return yd+=1,vd===null&&(vd=[]),pd(vd,e,t)}function xd(e,t){t=t.props.ref,e.ref=t===void 0?null:t}function Sd(e,t){throw t.$$typeof===D?Error(i(525)):(e=Object.prototype.toString.call(t),Error(i(31,e===`[object Object]`?`object with keys {`+Object.keys(t).join(`, `)+`}`:e)))}function Cd(e){function t(t,n){if(e){var r=t.deletions;r===null?(t.deletions=[n],t.flags|=16):r.push(n)}}function n(n,r){if(!e)return null;for(;r!==null;)t(n,r),r=r.sibling;return null}function r(e){for(var t=new Map;e!==null;)e.key===null?t.set(e.index,e):t.set(e.key,e),e=e.sibling;return t}function a(e,t){return e=Sc(e,t),e.index=0,e.sibling=null,e}function o(t,n,r){return t.index=r,e?(r=t.alternate)===null?(t.flags|=0x8000002,n):(r=r.index)<n?(t.flags|=2,n):r:(t.flags|=1048576,n)}function s(t){return e&&t.alternate===null&&(t.flags|=0x8000002),t}function c(e,t,n,r){return t===null||t.tag!==6?(t=Ec(n,e.mode,r),t.return=e,t):(t=a(t,n),t.return=e,t)}function l(e,t,n,r){var i=n.type;return i===A?(e=d(e,t,n.props.children,r,n.key),xd(e,n),e):t!==null&&(t.elementType===i||typeof i==`object`&&i&&i.$$typeof===I&&md(i)===t.type)?(t=a(t,n.props),xd(t,n),t.return=e,t):(t=wc(n.type,n.key,n.props,null,e.mode,r),xd(t,n),t.return=e,t)}function u(e,t,n,r){return t===null||t.tag!==4||t.stateNode.containerInfo!==n.containerInfo||t.stateNode.implementation!==n.implementation?(t=tl(n,e.mode,r),t.return=e,t):(t=a(t,n.children||[]),t.return=e,t)}function d(e,t,n,r,i){return t===null||t.tag!==7?(t=Tc(n,e.mode,r,i),t.return=e,t):(t=a(t,n),t.return=e,t)}function f(e,t,n){if(typeof t==`string`&&t!==``||typeof t==`number`||typeof t==`bigint`)return t=Ec(``+t,e.mode,n),t.return=e,t;if(typeof t==`object`&&t){switch(t.$$typeof){case O:return n=wc(t.type,t.key,t.props,null,e.mode,n),xd(n,t),n.return=e,n;case k:return t=tl(t,e.mode,n),t.return=e,t;case I:return t=md(t),f(e,t,n)}if(B(t)||oe(t))return t=Tc(t,e.mode,n,null),t.return=e,t;if(typeof t.then==`function`)return f(e,bd(t),n);if(t.$$typeof===P)return f(e,pu(e,t),n);Sd(e,t)}return null}function p(e,t,n,r){var i=t===null?null:t.key;if(typeof n==`string`&&n!==``||typeof n==`number`||typeof n==`bigint`)return i===null?c(e,t,``+n,r):null;if(typeof n==`object`&&n){switch(n.$$typeof){case O:return n.key===i?l(e,t,n,r):null;case k:return n.key===i?u(e,t,n,r):null;case I:return n=md(n),p(e,t,n,r)}if(B(n)||oe(n))return i===null?d(e,t,n,r,null):null;if(typeof n.then==`function`)return p(e,t,bd(n),r);if(n.$$typeof===P)return p(e,t,pu(e,n),r);Sd(e,n)}return null}function m(e,t,n,r,i){if(typeof r==`string`&&r!==``||typeof r==`number`||typeof r==`bigint`)return e=e.get(n)||null,c(t,e,``+r,i);if(typeof r==`object`&&r){switch(r.$$typeof){case O:return e=e.get(r.key===null?n:r.key)||null,l(t,e,r,i);case k:return e=e.get(r.key===null?n:r.key)||null,u(t,e,r,i);case I:return r=md(r),m(e,t,n,r,i)}if(B(r)||oe(r))return e=e.get(n)||null,d(t,e,r,i,null);if(typeof r.then==`function`)return m(e,t,n,bd(r),i);if(r.$$typeof===P)return m(e,t,n,pu(t,r),i);Sd(t,r)}return null}function h(i,a,s,c){for(var l=null,u=null,d=a,h=a=0,g=null;d!==null&&h<s.length;h++){d.index>h?(g=d,d=null):g=d.sibling;var _=p(i,d,s[h],c);if(_===null){d===null&&(d=g);break}e&&d&&_.alternate===null&&t(i,d),a=o(_,a,h),u===null?l=_:u.sibling=_,u=_,d=g}if(h===s.length)return n(i,d),X&&pl(i,h),l;if(d===null){for(;h<s.length;h++)(d=f(i,s[h],c))!==null&&(a=o(d,a,h),u===null?l=d:u.sibling=d,u=d);return X&&pl(i,h),l}for(d=r(d);h<s.length;h++)(g=m(d,i,h,s[h],c))!==null&&(e&&(_=g.alternate)!==null&&d.delete(_.key===null?h:_.key),a=o(g,a,h),u===null?l=g:u.sibling=g,u=g);return e&&d.forEach(function(e){return t(i,e)}),X&&pl(i,h),l}function g(a,s,c,l){if(c==null)throw Error(i(151));for(var u=null,d=null,h=s,g=s=0,_=null,v=c.next();h!==null&&!v.done;g++,v=c.next()){h.index>g?(_=h,h=null):_=h.sibling;var y=p(a,h,v.value,l);if(y===null){h===null&&(h=_);break}e&&h&&y.alternate===null&&t(a,h),s=o(y,s,g),d===null?u=y:d.sibling=y,d=y,h=_}if(v.done)return n(a,h),X&&pl(a,g),u;if(h===null){for(;!v.done;g++,v=c.next())(v=f(a,v.value,l))!==null&&(s=o(v,s,g),d===null?u=v:d.sibling=v,d=v);return X&&pl(a,g),u}for(h=r(h);!v.done;g++,v=c.next())(v=m(h,a,g,v.value,l))!==null&&(e&&(_=v.alternate)!==null&&h.delete(_.key===null?g:_.key),s=o(v,s,g),d===null?u=v:d.sibling=v,d=v);return e&&h.forEach(function(e){return t(a,e)}),X&&pl(a,g),u}function _(e,r,o,c){if(typeof o==`object`&&o&&o.type===A&&o.key===null&&o.props.ref===void 0&&(o=o.props.children),typeof o==`object`&&o){switch(o.$$typeof){case O:e:{for(var l=o.key;r!==null;){if(r.key===l){if((l=o.type)===A){if(r.tag===7){n(e,r.sibling),c=a(r,o.props.children),xd(c,o),c.return=e,e=c;break e}}else if(r.elementType===l||typeof l==`object`&&l&&l.$$typeof===I&&md(l)===r.type){n(e,r.sibling),c=a(r,o.props),xd(c,o),c.return=e,e=c;break e}n(e,r);break}t(e,r),r=r.sibling}o.type===A?(c=Tc(o.props.children,e.mode,c,o.key),xd(c,o),c.return=e,e=c):(c=wc(o.type,o.key,o.props,null,e.mode,c),xd(c,o),c.return=e,e=c)}return s(e);case k:e:{for(l=o.key;r!==null;){if(r.key===l){if(r.tag===4&&r.stateNode.containerInfo===o.containerInfo&&r.stateNode.implementation===o.implementation){n(e,r.sibling),c=a(r,o.children||[]),c.return=e,e=c;break e}n(e,r);break}t(e,r),r=r.sibling}c=tl(o,e.mode,c),c.return=e,e=c}return s(e);case I:return o=md(o),_(e,r,o,c)}if(B(o))return h(e,r,o,c);if(oe(o)){if(typeof(l=oe(o))!=`function`)throw Error(i(150));return o=l.call(o),g(e,r,o,c)}if(typeof o.then==`function`)return _(e,r,bd(o),c);if(o.$$typeof===P)return _(e,r,pu(e,o),c);Sd(e,o)}return typeof o==`string`&&o!==``||typeof o==`number`||typeof o==`bigint`?(o=``+o,r!==null&&r.tag===6?(n(e,r.sibling),c=a(r,o),c.return=e,e=c):(n(e,r),c=Ec(o,e.mode,c),c.return=e,e=c),s(e)):n(e,r)}return function(e,t,n,r){try{yd=0;var i=_(e,t,n,r);return vd=null,i}catch(t){if(t===cd||t===ud)throw t;var a=bc(29,t,null,e.mode);return a.lanes=r,a.return=e,a}}}var wd=Cd(!0),Td=Cd(!1),Ed=!1;function ef(e){e.updateQueue={baseState:e.memoizedState,firstBaseUpdate:null,lastBaseUpdate:null,shared:{pending:null,lanes:0,hiddenCallbacks:null},callbacks:null}}function tf(e,t){e=e.updateQueue,t.updateQueue===e&&(t.updateQueue={baseState:e.baseState,firstBaseUpdate:e.firstBaseUpdate,lastBaseUpdate:e.lastBaseUpdate,shared:e.shared,callbacks:null})}function nf(e){return{lane:e,tag:0,payload:null,callback:null,next:null}}function rf(e,t,n){var r=e.updateQueue;if(r===null)return null;if(r=r.shared,_y&2){var i=r.pending;return i===null?t.next=t:(t.next=i.next,i.next=t),r.pending=t,t=_c(e),gc(e,null,n),t}return pc(e,r,t,n),_c(e)}function af(e,t,n){if((t=t.updateQueue)!==null&&(t=t.shared,n&4194048)){var r=t.lanes;r&=e.pendingLanes,n|=r,t.lanes=n,on(e,n)}}function of(e,t){var n=e.updateQueue,r=e.alternate;if(r!==null&&(r=r.updateQueue,n===r)){var i=null,a=null;if((n=n.firstBaseUpdate)!==null){do{var o={lane:n.lane,tag:n.tag,payload:n.payload,callback:null,next:null};a===null?i=a=o:a=a.next=o,n=n.next}while(n!==null);a===null?i=a=t:a=a.next=t}else i=a=t;n={baseState:r.baseState,firstBaseUpdate:i,lastBaseUpdate:a,shared:r.shared,callbacks:r.callbacks},e.updateQueue=n}else(e=n.lastBaseUpdate)===null?n.firstBaseUpdate=t:e.next=t,n.lastBaseUpdate=t}var sf=!1;function cf(){if(sf){var e=Eu;if(e!==null)throw e}}function lf(e,t,n,r){sf=!1;var i=e.updateQueue;Ed=!1;var a=i.firstBaseUpdate,o=i.lastBaseUpdate,s=i.shared.pending;if(s!==null){i.shared.pending=null;var c=s,l=c.next;c.next=null,o===null?a=l:o.next=l,o=c;var u=e.alternate;u!==null&&(u=u.updateQueue,(s=u.lastBaseUpdate)!==o&&(s===null?u.firstBaseUpdate=l:s.next=l,u.lastBaseUpdate=c))}if(a!==null){var d=i.baseState;o=0,u=l=c=null,s=a;do{var f=s.lane&-536870913,p=f!==s.lane;if(p?(by&f)===f:(r&f)===f){f!==0&&f===Tu&&(sf=!0),u!==null&&(u=u.next={lane:0,tag:s.tag,payload:s.payload,callback:null,next:null});e:{var m=e,h=s;f=t;var g=n;switch(h.tag){case 1:if(typeof(m=h.payload)==`function`){d=m.call(g,d,f);break e}d=m;break e;case 3:m.flags=m.flags&-65537|128;case 0:if(m=h.payload,(f=typeof m==`function`?m.call(g,d,f):m)==null)break e;d=E({},d,f);break e;case 2:Ed=!0}}(f=s.callback)!==null&&(e.flags|=64,p&&(e.flags|=8192),(p=i.callbacks)===null?i.callbacks=[f]:p.push(f))}else p={lane:f,tag:s.tag,payload:s.payload,callback:s.callback,next:null},u===null?(l=u=p,c=d):u=u.next=p,o|=f;if((s=s.next)===null){if((s=i.shared.pending)===null)break;p=s,s=p.next,p.next=null,i.lastBaseUpdate=p,i.shared.pending=null}}while(1);u===null&&(c=d),i.baseState=c,i.firstBaseUpdate=l,i.lastBaseUpdate=u,a===null&&(i.shared.lanes=0),t2|=o,e.lanes=o,e.memoizedState=d}}function uf(e,t){if(typeof e!=`function`)throw Error(i(191,e));e.call(t)}function df(e,t){var n=e.callbacks;if(n!==null)for(e.callbacks=null,e=0;e<n.length;e++)uf(n[e],t)}var ff=de(null),pf=de(0);function mf(e,t){e=Ey,G(pf,e),G(ff,t),Ey=e|t.baseLanes}function hf(){G(pf,Ey),G(ff,ff.current)}function gf(){Ey=pf.current,W(ff),W(pf)}var _f=de(null),vf=null;function yf(e){var t=e.alternate;G(wf,wf.current&1),G(_f,e),vf===null&&(t===null||ff.current!==null||t.memoizedState!==null)&&(vf=e)}function bf(e){G(wf,wf.current),G(_f,e),vf===null&&(vf=e)}function xf(e){e.tag===22?(G(wf,wf.current),G(_f,e),vf===null&&(vf=e)):Sf()}function Sf(){G(wf,wf.current),G(_f,_f.current)}function Cf(e){W(_f),vf===e&&(vf=null),W(wf)}var wf=de(0);function Tf(e,t){G(_f,_f.current),G(wf,t)}function Ef(e){W(wf),W(_f),vf===e&&(vf=null)}function ep(e){for(var t=e;t!==null;){if(t.tag===13){var n=t.memoizedState;if(n!==null&&((n=n.dehydrated)===null||E8(n)||ex(n)))return t}else if(t.tag===19&&t.memoizedProps.revealOrder!==`independent`){if(t.flags&128)return t}else if(t.child!==null){t.child.return=t,t=t.child;continue}if(t===e)break;for(;t.sibling===null;){if(t.return===null||t.return===e)return null;t=t.return}t.sibling.return=t.return,t=t.sibling}return null}var tp=0,Q=null,np=null,rp=null,ip=!1,ap=!1,op=!1,sp=0,cp=0,lp=null,up=0;function dp(){throw Error(i(321))}function fp(e,t){if(t===null)return!1;for(var n=0;n<t.length&&n<e.length;n++)if(!ns(e[n],t[n]))return!1;return!0}function pp(e,t,n,r,i,a){return tp=a,Q=t,t.memoizedState=null,t.updateQueue=null,t.lanes=0,V.H=e===null||e.memoizedState===null?rg:ig,op=!1,a=n(r,i),op=!1,ap&&(a=hp(t,n,r,i)),mp(e),a}function mp(e){V.H=ng;var t=np!==null&&np.next!==null;if(tp=0,rp=np=Q=null,ip=!1,cp=0,lp=null,t)throw Error(i(300));e===null||xg||(e=e.dependencies)!==null&&uu(e)&&(xg=!0)}function hp(e,t,n,r){Q=e;var a=0;do{if(ap&&(lp=null),cp=0,ap=!1,25<=a)throw Error(i(301));if(a+=1,rp=np=null,e.updateQueue!=null){var o=e.updateQueue;o.lastEffect=null,o.events=null,o.stores=null,o.memoCache!=null&&(o.memoCache.index=0)}V.H=ag,o=t(n,r)}while(ap);return o}function gp(){var e=V.H,t=e.useState()[0];return t=typeof t.then==`function`?Cp(t):t,e=e.useState()[0],(np===null?null:np.memoizedState)!==e&&(Q.flags|=1024),t}function _p(){var e=sp!==0;return sp=0,e}function vp(e,t,n){t.updateQueue=e.updateQueue,t.flags&=-2053,e.lanes&=~n}function yp(e){if(ip){for(e=e.memoizedState;e!==null;){var t=e.queue;t!==null&&(t.pending=null),e=e.next}ip=!1}tp=0,rp=np=Q=null,ap=!1,cp=sp=0,lp=null}function bp(){var e={memoizedState:null,baseState:null,baseQueue:null,queue:null,next:null};return rp===null?Q.memoizedState=rp=e:rp=rp.next=e,rp}function xp(){if(np===null){var e=Q.alternate;e=e===null?null:e.memoizedState}else e=np.next;var t=rp===null?Q.memoizedState:rp.next;if(t!==null)rp=t,np=e;else{if(e===null)throw Q.alternate===null?Error(i(467)):Error(i(310));np=e,e={memoizedState:np.memoizedState,baseState:np.baseState,baseQueue:np.baseQueue,queue:np.queue,next:null},rp===null?Q.memoizedState=rp=e:rp=rp.next=e}return rp}function Sp(){return{lastEffect:null,events:null,stores:null,memoCache:null}}function Cp(e){var t=cp;return cp+=1,lp===null&&(lp=[]),e=pd(lp,e,t),t=Q,(rp===null?t.memoizedState:rp.next)===null&&(t=t.alternate,V.H=t===null||t.memoizedState===null?rg:ig),e}function wp(e){if(typeof e==`object`&&e){if(typeof e.then==`function`)return Cp(e);if(e.$$typeof===z)return;if(e.$$typeof===P)return fu(e)}throw Error(i(438,String(e)))}function Tp(e){var t=null,n=Q.updateQueue;if(n!==null&&(t=n.memoCache),t==null){var r=Q.alternate;r!==null&&(r=r.updateQueue)!==null&&(r=r.memoCache)!=null&&(t={data:r.data.map(function(e){return e.slice()}),index:0})}if(t??={data:[],index:0},n===null&&(n=Sp(),Q.updateQueue=n),n.memoCache=t,(n=t.data[t.index])===void 0)for(n=t.data[t.index]=Array(e),r=0;r<e;r++)n[r]=ie;return t.index++,n}function Ep(e,t){return typeof t==`function`?t(e):t}function em(e){return tm(xp(),np,e)}function tm(e,t,n){var r=e.queue;if(r===null)throw Error(i(311));r.lastRenderedReducer=n;var a=e.baseQueue,o=r.pending;if(o!==null){if(a!==null){var s=a.next;a.next=o.next,o.next=s}t.baseQueue=a=o,r.pending=null}if(o=e.baseState,a===null)e.memoizedState=o;else{t=a.next;var c=s=null,l=null,u=t,d=!1;do{var f=u.lane&-536870913;if(f===u.lane?(tp&f)===f:(by&f)===f){var p=u.revertLane;if(p===0)l!==null&&(l=l.next={lane:0,revertLane:0,gesture:null,action:u.action,hasEagerState:u.hasEagerState,eagerState:u.eagerState,next:null}),f===Tu&&(d=!0);else if((tp&p)===p){u=u.next,p===Tu&&(d=!0);continue}else f={lane:0,revertLane:u.revertLane,gesture:null,action:u.action,hasEagerState:u.hasEagerState,eagerState:u.eagerState,next:null},l===null?(c=l=f,s=o):l=l.next=f,Q.lanes|=p,t2|=p;f=u.action,op&&n(o,f),o=u.hasEagerState?u.eagerState:n(o,f)}else p={lane:f,revertLane:u.revertLane,gesture:u.gesture,action:u.action,hasEagerState:u.hasEagerState,eagerState:u.eagerState,next:null},l===null?(c=l=p,s=o):l=l.next=p,Q.lanes|=f,t2|=f;u=u.next}while(u!==null&&u!==t);if(l===null?s=o:l.next=c,!ns(o,e.memoizedState)&&(xg=!0,d&&(n=Eu)!==null))throw n;e.memoizedState=o,e.baseState=s,e.baseQueue=l,r.lastRenderedState=o}return a===null&&(r.lanes=0),[e.memoizedState,r.dispatch]}function nm(e){var t=xp(),n=t.queue;if(n===null)throw Error(i(311));n.lastRenderedReducer=e;var r=n.dispatch,a=n.pending,o=t.memoizedState;if(a!==null){n.pending=null;var s=a=a.next;do o=e(o,s.action),s=s.next;while(s!==a);ns(o,t.memoizedState)||(xg=!0),t.memoizedState=o,t.baseQueue===null&&(t.baseState=o),n.lastRenderedState=o}return[o,r]}function rm(e,t,n){var r=Q,a=xp(),o=X;if(o){if(n===void 0)throw Error(i(407));n=n()}else n=t();var s=!ns((np||a).memoizedState,n);if(s&&(a.memoizedState=n,xg=!0),a=a.queue,th(om.bind(null,r,a,e),[e]),e=a.getSnapshot!==t||s||rp!==null&&!!(rp.memoizedState.tag&1),Cm(e?9:8,{destroy:void 0},am.bind(null,r,a,n,t),null),e){if(r.flags|=2048,vy===null)throw Error(i(349));o||tp&127||im(r,t,n)}return n}function im(e,t,n){e.flags|=16384,e={getSnapshot:t,value:n},(t=Q.updateQueue)===null?(t=Sp(),Q.updateQueue=t,t.stores=[e]):(n=t.stores)===null?t.stores=[e]:n.push(e)}function am(e,t,n,r){t.value=n,t.getSnapshot=r,sm(t)&&cm(e)}function om(e,t,n){return n(function(){sm(t)&&cm(e)})}function sm(e){var t=e.getSnapshot;e=e.value;try{var n=t();return!ns(e,n)}catch{return!0}}function cm(e){var t=hc(e,2);t!==null&&n4(t,e,2)}function lm(e){var t=bp();if(typeof e==`function`){var n=e;if(e=n(),op){ht(!0);try{n()}finally{ht(!1)}}}return t.memoizedState=t.baseState=e,t.queue={pending:null,lanes:0,dispatch:null,lastRenderedReducer:Ep,lastRenderedState:e},t}function um(e,t,n,r){return e.baseState=n,tm(e,np,typeof r==`function`?r:Ep)}function dm(e,t,n,r,a){if(Eh(e))throw Error(i(485));if((e=t.action)!==null){var o={payload:a,action:e,next:null,isTransition:!0,status:`pending`,value:null,reason:null,listeners:[],then:function(e){o.listeners.push(e)}};V.T===null?o.isTransition=!1:n(!0),r(o),(n=t.pending)===null?(o.next=t.pending=o,fm(t,o)):(o.next=n.next,t.pending=n.next=o)}}function fm(e,t){var n=t.action,r=t.payload,i=e.state;if(t.isTransition){var a=V.T,o={};o.types=a===null?null:a.types,V.T=o;try{var s=n(i,r),c=V.S;c!==null&&c(o,s),pm(e,t,s)}catch(n){hm(e,t,n)}finally{a!==null&&o.types!==null&&(a.types=o.types),V.T=a}}else try{a=n(i,r),pm(e,t,a)}catch(n){hm(e,t,n)}}function pm(e,t,n){typeof n==`object`&&n&&typeof n.then==`function`?n.then(function(n){mm(e,t,n)},function(n){return hm(e,t,n)}):mm(e,t,n)}function mm(e,t,n){t.status=`fulfilled`,t.value=n,gm(t),e.state=n,(t=e.pending)!==null&&((n=t.next)===t?e.pending=null:(n=n.next,t.next=n,fm(e,n)))}function hm(e,t,n){var r=e.pending;if(e.pending=null,r!==null){r=r.next;do t.status=`rejected`,t.reason=n,gm(t),t=t.next;while(t!==r)}e.action=null}function gm(e){e=e.listeners;for(var t=0;t<e.length;t++)(0,e[t])()}function _m(e,t){return t}function vm(e,t){if(X){var n=vy.formState;if(n!==null){e:{var r=Q;if(X){if(yl){t:{for(var i=yl,a=xl;i.nodeType!==8;)if(!a||(i=nx(i.nextSibling))===null){i=null;break t}a=i.data,i=a===`F!`||a===`F`?i:null}if(i){yl=nx(i.nextSibling),r=i.data===`F!`;break e}}Cl(r)}r=!1}r&&(t=n[0])}}return n=bp(),n.memoizedState=n.baseState=t,r={pending:null,lanes:0,dispatch:null,lastRenderedReducer:_m,lastRenderedState:t},n.queue=r,n=Ch.bind(null,Q,r),r.dispatch=n,r=lm(!1),a=Th.bind(null,Q,!1,r.queue),r=bp(),i={state:t,dispatch:null,action:e,pending:null},r.queue=i,n=dm.bind(null,Q,i,a,n),i.dispatch=n,r.memoizedState=e,[t,n,!1]}function ym(e){return bm(xp(),np,e)}function bm(e,t,n){if(t=tm(e,t,_m)[0],e=em(Ep)[0],typeof t==`object`&&t&&typeof t.then==`function`)try{var r=Cp(t)}catch(e){throw e===cd?ud:e}else r=t;t=xp();var i=t.queue,a=i.dispatch;return n!==t.memoizedState&&(Q.flags|=2048,Cm(9,{destroy:void 0},xm.bind(null,i,n),null)),[r,a,e]}function xm(e,t){e.action=t}function Sm(e){var t=xp(),n=np;if(n!==null)return bm(t,n,e);xp(),t=t.memoizedState,n=xp();var r=n.queue.dispatch;return n.memoizedState=e,[t,r,!1]}function Cm(e,t,n,r){return e={tag:e,create:n,deps:r,inst:t,next:null},(t=Q.updateQueue)===null&&(t=Sp(),Q.updateQueue=t),(n=t.lastEffect)===null?t.lastEffect=e.next=e:(r=n.next,n.next=e,e.next=r,t.lastEffect=e),e}function wm(){return xp().memoizedState}function Tm(e,t,n,r){var i=bp();Q.flags|=e,i.memoizedState=Cm(1|t,{destroy:void 0},n,r===void 0?null:r)}function Em(e,t,n,r){var i=xp();r=r===void 0?null:r;var a=i.memoizedState.inst;np!==null&&r!==null&&fp(r,np.memoizedState.deps)?i.memoizedState=Cm(t,a,n,r):(Q.flags|=e,i.memoizedState=Cm(1|t,a,n,r))}function eh(e,t){Tm(8390656,8,e,t)}function th(e,t){Em(2048,8,e,t)}function nh(e){Q.flags|=4;var t=Q.updateQueue;if(t===null)t=Sp(),Q.updateQueue=t,t.events=[e];else{var n=t.events;n===null?t.events=[e]:n.push(e)}}function rh(e){var t=xp().memoizedState;return nh({ref:t,nextImpl:e}),function(){if(_y&2)throw Error(i(440));return t.impl.apply(void 0,arguments)}}function ih(e,t){return Em(4,2,e,t)}function ah(e,t){return Em(4,4,e,t)}function oh(e,t){if(typeof t==`function`){e=e();var n=t(e);return function(){typeof n==`function`?n():t(null)}}if(t!=null)return e=e(),t.current=e,function(){t.current=null}}function sh(e,t,n){n=n==null?null:n.concat([e]),Em(4,4,oh.bind(null,t,e),n)}function ch(){}function lh(e,t){var n=xp();t=t===void 0?null:t;var r=n.memoizedState;return t!==null&&fp(t,r[1])?r[0]:(n.memoizedState=[e,t],e)}function uh(e,t){var n=xp();t=t===void 0?null:t;var r=n.memoizedState;if(t!==null&&fp(t,r[1]))return r[0];if(r=e(),op){ht(!0);try{e()}finally{ht(!1)}}return n.memoizedState=[r,t],r}function dh(e,t,n){return n===void 0||tp&0x40000000&&!(by&261930)?e.memoizedState=t:(e.memoizedState=n,e=e4(),Q.lanes|=e,t2|=e,n)}function fh(e,t,n,r){return ns(n,t)?n:ff.current===null?!(tp&106)||tp&0x40000000&&!(by&261930)?(xg=!0,e.memoizedState=n):(e=e4(),Q.lanes|=e,t2|=e,t):(e=dh(e,n,r),ns(e,t)||(xg=!0),e)}function ph(e,t,n,r,i){var a=H.p;H.p=a!==0&&8>a?a:8;var o=V.T,s={};s.types=o===null?null:o.types,V.T=s,Th(e,!1,t,n);try{var c=i(),l=V.S;l!==null&&l(s,c),typeof c==`object`&&c&&typeof c.then==`function`?wh(e,t,nd(c,r),E2(e)):wh(e,t,r,E2(e))}catch(n){wh(e,t,{then:function(){},status:`rejected`,reason:n},E2())}finally{H.p=a,o!==null&&s.types!==null&&(o.types=s.types),V.T=o}}function mh(){}function hh(e,t,n,r){if(e.tag!==5)throw Error(i(476));ph(e,gh(e).queue,t,le,n===null?mh:function(){return _h(e),n(r)})}function gh(e){var t=e.memoizedState;if(t!==null)return t;t={memoizedState:le,baseState:le,baseQueue:null,queue:{pending:null,lanes:0,dispatch:null,lastRenderedReducer:Ep,lastRenderedState:le},next:null};var n={};return t.next={memoizedState:n,baseState:n,baseQueue:null,queue:{pending:null,lanes:0,dispatch:null,lastRenderedReducer:Ep,lastRenderedState:n},next:null},e.memoizedState=t,(e=e.alternate)!==null&&(e.memoizedState=t),t}function _h(e){var t=gh(e);t.next===null&&(t=e.alternate.memoizedState),wh(e,t.next.queue,{},E2())}function vh(){return fu(_5)}function yh(){return xp().memoizedState}function bh(){return xp().memoizedState}function xh(e){for(var t=e.return;t!==null;){switch(t.tag){case 24:case 3:var n=E2();e=nf(n);var r=rf(t,e,n);r!==null&&(n4(r,t,n),af(r,t,n)),t={cache:yu()},e.payload=t;return}t=t.return}}function Sh(e,t,n){var r=E2();n={lane:r,revertLane:0,gesture:null,action:n,hasEagerState:!1,eagerState:null,next:null},Eh(e)?eg(t,n):(n=mc(e,t,n,r))!==null&&(n4(n,e,r),tg(n,t,r))}function Ch(e,t,n){wh(e,t,n,E2())}function wh(e,t,n,r){var i={lane:r,revertLane:0,gesture:null,action:n,hasEagerState:!1,eagerState:null,next:null};if(Eh(e))eg(t,i);else{var a=e.alternate;if(e.lanes===0&&(a===null||a.lanes===0)&&(a=t.lastRenderedReducer)!==null)try{var o=t.lastRenderedState,s=a(o,n);if(i.hasEagerState=!0,i.eagerState=s,ns(s,o))return pc(e,t,i,0),vy===null&&fc(),!1}catch{}if((n=mc(e,t,i,r))!==null)return n4(n,e,r),tg(n,t,r),!0}return!1}function Th(e,t,n,r){if(r={lane:2,revertLane:e6(),gesture:null,action:r,hasEagerState:!1,eagerState:null,next:null},Eh(e)){if(t)throw Error(i(479))}else(t=mc(e,n,r,2))!==null&&n4(t,e,2)}function Eh(e){var t=e.alternate;return e===Q||t!==null&&t===Q}function eg(e,t){ap=ip=!0;var n=e.pending;n===null?t.next=t:(t.next=n.next,n.next=t),e.pending=t}function tg(e,t,n){if(n&4194048){var r=t.lanes;r&=e.pendingLanes,n|=r,t.lanes=n,on(e,n)}}var ng={readContext:fu,use:wp,useCallback:dp,useContext:dp,useEffect:dp,useImperativeHandle:dp,useLayoutEffect:dp,useInsertionEffect:dp,useMemo:dp,useReducer:dp,useRef:dp,useState:dp,useDebugValue:dp,useDeferredValue:dp,useTransition:dp,useSyncExternalStore:dp,useId:dp,useHostTransitionStatus:dp,useFormState:dp,useActionState:dp,useOptimistic:dp,useMemoCache:dp,useCacheRefresh:dp,useEffectEvent:dp},rg={readContext:fu,use:wp,useCallback:function(e,t){return bp().memoizedState=[e,t===void 0?null:t],e},useContext:fu,useEffect:eh,useImperativeHandle:function(e,t,n){n=n==null?null:n.concat([e]),Tm(4194308,4,oh.bind(null,t,e),n)},useLayoutEffect:function(e,t){return Tm(4194308,4,e,t)},useInsertionEffect:function(e,t){Tm(4,2,e,t)},useMemo:function(e,t){var n=bp();t=t===void 0?null:t;var r=e();if(op){ht(!0);try{e()}finally{ht(!1)}}return n.memoizedState=[r,t],r},useReducer:function(e,t,n){var r=bp();if(n!==void 0){var i=n(t);if(op){ht(!0);try{n(t)}finally{ht(!1)}}}else i=t;return r.memoizedState=r.baseState=i,e={pending:null,lanes:0,dispatch:null,lastRenderedReducer:e,lastRenderedState:i},r.queue=e,e=e.dispatch=Sh.bind(null,Q,e),[r.memoizedState,e]},useRef:function(e){var t=bp();return e={current:e},t.memoizedState=e},useState:function(e){e=lm(e);var t=e.queue,n=Ch.bind(null,Q,t);return t.dispatch=n,[e.memoizedState,n]},useDebugValue:ch,useDeferredValue:function(e,t){return dh(bp(),e,t)},useTransition:function(){var e=lm(!1);return e=ph.bind(null,Q,e.queue,!0,!1),bp().memoizedState=e,[!1,e]},useSyncExternalStore:function(e,t,n){var r=Q,a=bp();if(X){if(n===void 0)throw Error(i(407));n=n()}else{if(n=t(),vy===null)throw Error(i(349));by&127||im(r,t,n)}a.memoizedState=n;var o={value:n,getSnapshot:t};return a.queue=o,eh(om.bind(null,r,o,e),[e]),r.flags|=2048,Cm(9,{destroy:void 0},am.bind(null,r,o,n,t),null),n},useId:function(){var e=bp(),t=vy.identifierPrefix;if(X){var n=fl,r=dl;n=(r&~(1<<32-gt(r)-1)).toString(32)+n,t=`_`+t+`R_`+n,n=sp++,0<n&&(t+=`H`+n.toString(32)),t+=`_`}else n=up++,t=`_`+t+`r_`+n.toString(32)+`_`;return e.memoizedState=t},useHostTransitionStatus:vh,useFormState:vm,useActionState:vm,useOptimistic:function(e){var t=bp();t.memoizedState=t.baseState=e;var n={pending:null,lanes:0,dispatch:null,lastRenderedReducer:null,lastRenderedState:null};return t.queue=n,t=Th.bind(null,Q,!0,n),n.dispatch=t,[e,t]},useMemoCache:Tp,useCacheRefresh:function(){return bp().memoizedState=xh.bind(null,Q)},useEffectEvent:function(e){var t=bp(),n={impl:e};return t.memoizedState=n,function(){if(_y&2)throw Error(i(440));return n.impl.apply(void 0,arguments)}}},ig={readContext:fu,use:wp,useCallback:lh,useContext:fu,useEffect:th,useImperativeHandle:sh,useInsertionEffect:ih,useLayoutEffect:ah,useMemo:uh,useReducer:em,useRef:wm,useState:function(){return em(Ep)},useDebugValue:ch,useDeferredValue:function(e,t){return fh(xp(),np.memoizedState,e,t)},useTransition:function(){var e=em(Ep)[0],t=xp().memoizedState;return[typeof e==`boolean`?e:Cp(e),t]},useSyncExternalStore:rm,useId:yh,useHostTransitionStatus:vh,useFormState:ym,useActionState:ym,useOptimistic:function(e,t){return um(xp(),np,e,t)},useMemoCache:Tp,useCacheRefresh:bh,useEffectEvent:rh},ag={readContext:fu,use:wp,useCallback:lh,useContext:fu,useEffect:th,useImperativeHandle:sh,useInsertionEffect:ih,useLayoutEffect:ah,useMemo:uh,useReducer:nm,useRef:wm,useState:function(){return nm(Ep)},useDebugValue:ch,useDeferredValue:function(e,t){var n=xp();return np===null?dh(n,e,t):fh(n,np.memoizedState,e,t)},useTransition:function(){var e=nm(Ep)[0],t=xp().memoizedState;return[typeof e==`boolean`?e:Cp(e),t]},useSyncExternalStore:rm,useId:yh,useHostTransitionStatus:vh,useFormState:Sm,useActionState:Sm,useOptimistic:function(e,t){var n=xp();return np===null?(n.baseState=e,[e,n.queue.dispatch]):um(n,np,e,t)},useMemoCache:Tp,useCacheRefresh:bh,useEffectEvent:rh};function og(e,t,n,r){t=e.memoizedState,n=n(r,t),n=n==null?t:E({},t,n),e.memoizedState=n,e.lanes===0&&(e.updateQueue.baseState=n)}var sg={enqueueSetState:function(e,t,n){e=e._reactInternals;var r=E2(),i=nf(r);i.payload=t,n!=null&&(i.callback=n),(t=rf(e,i,r))!==null&&(n4(t,e,r),af(t,e,r))},enqueueReplaceState:function(e,t,n){e=e._reactInternals;var r=E2(),i=nf(r);i.tag=1,i.payload=t,n!=null&&(i.callback=n),(t=rf(e,i,r))!==null&&(n4(t,e,r),af(t,e,r))},enqueueForceUpdate:function(e,t){e=e._reactInternals;var n=E2(),r=nf(n);r.tag=2,t!=null&&(r.callback=t),(t=rf(e,r,n))!==null&&(n4(t,e,n),af(t,e,n))}};function cg(e,t,n,r,i,a,o){return typeof(e=e.stateNode).shouldComponentUpdate==`function`?e.shouldComponentUpdate(r,a,o):t.prototype&&t.prototype.isPureReactComponent?!rs(n,r)||!rs(i,a):!0}function lg(e,t,n,r){e=t.state,typeof t.componentWillReceiveProps==`function`&&t.componentWillReceiveProps(n,r),typeof t.UNSAFE_componentWillReceiveProps==`function`&&t.UNSAFE_componentWillReceiveProps(n,r),t.state!==e&&sg.enqueueReplaceState(t,t.state,null)}function ug(e,t){var n=t;if(`ref`in t)for(var r in n={},t)r!==`ref`&&(n[r]=t[r]);if(e=e.defaultProps)for(var i in n===t&&(n=E({},n)),e)n[i]===void 0&&(n[i]=e[i]);return n}function dg(e){cc(e)}function fg(e){console.error(e)}function pg(e){cc(e)}function mg(e,t){try{(0,e.onUncaughtError)(t.value,{componentStack:t.stack})}catch(e){setTimeout(function(){throw e})}}function hg(e,t,n){try{(0,e.onCaughtError)(n.value,{componentStack:n.stack,errorBoundary:t.tag===1?t.stateNode:null})}catch(e){setTimeout(function(){throw e})}}function gg(e,t,n){return n=nf(n),n.tag=3,n.payload={element:null},n.callback=function(){mg(e,t)},n}function _g(e){return e=nf(e),e.tag=3,e}function vg(e,t,n,r){var i=n.type.getDerivedStateFromError;if(typeof i==`function`){var a=r.value;e.payload=function(){return i(a)},e.callback=function(){hg(t,n,r)}}var o=n.stateNode;o!==null&&typeof o.componentDidCatch==`function`&&(e.callback=function(){hg(t,n,r),typeof i!=`function`&&(p2===null?p2=new Set([this]):p2.add(this));var e=r.stack;this.componentDidCatch(r.value,{componentStack:e===null?``:e})})}function yg(e,t,n,r,a){if(n.flags|=32768,typeof r==`object`&&r&&typeof r.then==`function`){if((t=n.alternate)!==null&&lu(t,n,a,!0),(n=_f.current)!==null){switch(n.tag){case 31:case 13:case 19:return vf===null?m4():n.alternate===null&&e2===0&&(e2=3),n.flags&=-257,n.flags|=65536,n.lanes=a,r===dd?n.flags|=16384:((t=n.updateQueue)===null?n.updateQueue=new Set([r]):t.add(r),l3(e,r,a)),!1;case 22:return n.flags|=65536,r===dd?n.flags|=16384:((t=n.updateQueue)===null?(t={transitions:null,markerInstances:null,retryQueue:new Set([r])},n.updateQueue=t):(n=t.retryQueue)===null?t.retryQueue=new Set([r]):n.add(r),l3(e,r,a)),!1}throw Error(i(435,n.tag))}return l3(e,r,a),m4(),!1}if(X)return(t=_f.current)===null?(r!==Sl&&(t=Error(i(423),{cause:r}),Z(rl(t,n))),e=e.current.alternate,e.flags|=65536,a&=-a,e.lanes|=a,r=rl(r,n),a=gg(e.stateNode,r,a),of(e,a),e2!==4&&(e2=2)):(!(t.flags&65536)&&(t.flags|=256),t.flags|=65536,t.lanes=a,r!==Sl&&(e=Error(i(422),{cause:r}),Z(rl(e,n)))),!1;var o=Error(i(520),{cause:r});if(o=rl(o,n),o2===null?o2=[o]:o2.push(o),e2!==4&&(e2=2),t===null)return!0;r=rl(r,n),n=t;do{switch(n.tag){case 3:return n.flags|=65536,e=a&-a,n.lanes|=e,e=gg(n.stateNode,r,e),of(n,e),!1;case 1:if(t=n.type,o=n.stateNode,!(n.flags&128)&&(typeof t.getDerivedStateFromError==`function`||o!==null&&typeof o.componentDidCatch==`function`&&(p2===null||!p2.has(o))))return n.flags|=65536,a&=-a,n.lanes|=a,a=_g(a),vg(a,e,n,r),of(n,a),!1;break;case 22:if(n.memoizedState!==null)return n.flags|=65536,!1}n=n.return}while(n!==null);return!1}var bg=Error(i(461)),xg=!1;function Sg(e,t,n,r){t.child=e===null?Td(t,null,n,r):wd(t,e.child,n,r)}function Cg(e,t,n,r,i){n=n.render;var a=t.ref;if(`ref`in r){var o={};for(var s in r)s!==`ref`&&(o[s]=r[s])}else o=r;return du(t),r=pp(e,t,n,o,a,i),s=_p(),e!==null&&!xg?(vp(e,t,i),w_(e,t,i)):(X&&s&&hl(t),t.flags|=1,Sg(e,t,r,i),t.child)}function wg(e,t,n,r,i){if(e===null){var a=n.type;return typeof a==`function`&&!xc(a)&&a.defaultProps===void 0&&n.compare===null?(t.tag=15,t.type=a,Tg(e,t,a,r,i)):(e=wc(n.type,null,r,t,t.mode,i),e.ref=t.ref,e.return=t,t.child=e)}if(a=e.child,!T_(e,i)){var o=a.memoizedProps;if(n=n.compare,n=n===null?rs:n,n(o,r)&&e.ref===t.ref)return w_(e,t,i)}return t.flags|=1,e=Sc(a,r),e.ref=t.ref,e.return=t,t.child=e}function Tg(e,t,n,r,i){if(e!==null){var a=e.memoizedProps;if(rs(a,r)&&e.ref===t.ref){if(xg=!1,t.pendingProps=r=a,T_(e,i))e.flags&131072&&(xg=!0);else return t.lanes=e.lanes,w_(e,t,i)}}return o_(e,t,n,r,i)}function Eg(e,t,n,r){var i=r.children,a=e===null?null:e.memoizedState;if(e===null&&t.stateNode===null&&(t.stateNode={_visibility:1,_pendingMarkers:null,_retryCache:null,_transitions:null}),r.mode===`hidden`){if(t.flags&128){if(a=a===null?n:a.baseLanes|n,e!==null){for(r=t.child=e.child,i=0;r!==null;)i=i|r.lanes|r.childLanes,r=r.sibling;r=i&~a}else r=0,t.child=null;return t_(e,t,a,n,r)}if(n&536870912)t.memoizedState={baseLanes:0,cachePool:null},e!==null&&od(t,a===null?null:a.cachePool),a===null?hf():mf(t,a),xf(t);else return r=t.lanes=536870912,t_(e,t,a===null?n:a.baseLanes|n,n,r)}else a===null?(e!==null&&od(t,null),hf(),Sf()):(od(t,a.cachePool),mf(t,a),Sf(),t.memoizedState=null);return Sg(e,t,i,n),t.child}function e_(e,t){return e!==null&&e.tag===22||t.stateNode!==null||(t.stateNode={_visibility:1,_pendingMarkers:null,_retryCache:null,_transitions:null}),t.sibling}function t_(e,t,n,r,i){var a=ad();return a=a===null?null:{parent:vu._currentValue,pool:a},t.memoizedState={baseLanes:n,cachePool:a},e!==null&&od(t,null),hf(),xf(t),e!==null&&lu(e,t,r,!0),t.childLanes=i,null}function n_(e,t){return t=h_({mode:t.mode,children:t.children},e.mode),t.ref=e.ref,e.child=t,t.return=e,t}function r_(e,t,n){return wd(t,e.child,null,n),e=n_(t,t.pendingProps),e.flags|=2,Cf(t),t.memoizedState=null,e}function i_(e,t,n){var r=t.pendingProps,a=!!(t.flags&128);if(t.flags&=-129,e===null){if(X){if(r.mode===`hidden`)return e=n_(t,r),t.lanes=536870912,e.memoizedState={baseLanes:0,cachePool:null},e_(null,e);if(bf(t),(e=yl)?(e=T8(e,xl),(e=e!==null&&e.data===`&`?e:null)!==null&&(t.memoizedState={dehydrated:e,treeContext:ul===null?null:{id:dl,overflow:fl},retryLane:536870912,hydrationErrors:null},n=el(e),n.return=t,t.child=n,vl=t,yl=null)):e=null,e===null)throw Cl(t);return t.lanes=536870912,null}return n_(t,r)}var o=e.memoizedState;if(o!==null){var s=o.dehydrated;if(bf(t),a){if(t.flags&256)t.flags&=-257,t=r_(e,t,n);else if(t.memoizedState!==null)t.child=e.child,t.flags|=128,t=null;else throw Error(i(558))}else if(xg||lu(e,t,n,!1),a=(n&e.childLanes)!==0,xg||a){if(ff.current===null){if((r=vy)!==null&&(s=sn(r,n))!==0&&s!==o.retryLane)throw o.retryLane=s,hc(e,s),n4(r,e,s),bg;m4()}t=r_(e,t,n)}else e=o.treeContext,yl=nx(s.nextSibling),vl=t,X=!0,bl=null,xl=!1,e!==null&&_l(t,e),t=n_(t,r),t.flags|=0x8001000;return t}return e=Sc(e.child,{mode:r.mode,children:r.children}),e.ref=t.ref,t.child=e,e.return=t,e}function a_(e,t){var n=t.ref;if(n===null)e!==null&&e.ref!==null&&(t.flags|=4194816);else{if(typeof n!=`function`&&typeof n!=`object`)throw Error(i(284));(e===null||e.ref!==n)&&(t.flags|=4194816)}}function o_(e,t,n,r,i){return du(t),n=pp(e,t,n,r,void 0,i),r=_p(),e!==null&&!xg?(vp(e,t,i),w_(e,t,i)):(X&&r&&hl(t),t.flags|=1,Sg(e,t,n,i),t.child)}function s_(e,t,n,r,i,a){return du(t),t.updateQueue=null,n=hp(t,r,n,i),mp(e),r=_p(),e!==null&&!xg?(vp(e,t,a),w_(e,t,a)):(X&&r&&hl(t),t.flags|=1,Sg(e,t,n,a),t.child)}function c_(e,t,n,r,i){if(du(t),t.stateNode===null){var a=vc,o=n.contextType;typeof o==`object`&&o&&(a=fu(o)),a=new n(r,a),t.memoizedState=a.state!==null&&a.state!==void 0?a.state:null,a.updater=sg,t.stateNode=a,a._reactInternals=t,a=t.stateNode,a.props=r,a.state=t.memoizedState,a.refs={},ef(t),o=n.contextType,a.context=typeof o==`object`&&o?fu(o):vc,a.state=t.memoizedState,typeof(o=n.getDerivedStateFromProps)==`function`&&(og(t,n,o,r),a.state=t.memoizedState),typeof n.getDerivedStateFromProps==`function`||typeof a.getSnapshotBeforeUpdate==`function`||typeof a.UNSAFE_componentWillMount!=`function`&&typeof a.componentWillMount!=`function`||(o=a.state,typeof a.componentWillMount==`function`&&a.componentWillMount(),typeof a.UNSAFE_componentWillMount==`function`&&a.UNSAFE_componentWillMount(),o!==a.state&&sg.enqueueReplaceState(a,a.state,null),lf(t,r,a,i),cf(),a.state=t.memoizedState),typeof a.componentDidMount==`function`&&(t.flags|=4194308),r=!0}else if(e===null){a=t.stateNode;var s=t.memoizedProps,c=ug(n,s);a.props=c;var l=a.context,u=n.contextType;o=vc,typeof u==`object`&&u&&(o=fu(u));var d=n.getDerivedStateFromProps;u=typeof d==`function`||typeof a.getSnapshotBeforeUpdate==`function`,s=t.pendingProps!==s,u||typeof a.UNSAFE_componentWillReceiveProps!=`function`&&typeof a.componentWillReceiveProps!=`function`||(s||l!==o)&&lg(t,a,r,o),Ed=!1;var f=t.memoizedState;a.state=f,lf(t,r,a,i),cf(),l=t.memoizedState,s||f!==l||Ed?(typeof d==`function`&&(og(t,n,d,r),l=t.memoizedState),(c=Ed||cg(t,n,c,r,f,l,o))?(u||typeof a.UNSAFE_componentWillMount!=`function`&&typeof a.componentWillMount!=`function`||(typeof a.componentWillMount==`function`&&a.componentWillMount(),typeof a.UNSAFE_componentWillMount==`function`&&a.UNSAFE_componentWillMount()),typeof a.componentDidMount==`function`&&(t.flags|=4194308)):(typeof a.componentDidMount==`function`&&(t.flags|=4194308),t.memoizedProps=r,t.memoizedState=l),a.props=r,a.state=l,a.context=o,r=c):(typeof a.componentDidMount==`function`&&(t.flags|=4194308),r=!1)}else{a=t.stateNode,tf(e,t),o=t.memoizedProps,u=ug(n,o),a.props=u,d=t.pendingProps,f=a.context,l=n.contextType,c=vc,typeof l==`object`&&l&&(c=fu(l)),s=n.getDerivedStateFromProps,(l=typeof s==`function`||typeof a.getSnapshotBeforeUpdate==`function`)||typeof a.UNSAFE_componentWillReceiveProps!=`function`&&typeof a.componentWillReceiveProps!=`function`||(o!==d||f!==c)&&lg(t,a,r,c),Ed=!1,f=t.memoizedState,a.state=f,lf(t,r,a,i),cf();var p=t.memoizedState;o!==d||f!==p||Ed||e!==null&&e.dependencies!==null&&uu(e.dependencies)?(typeof s==`function`&&(og(t,n,s,r),p=t.memoizedState),(u=Ed||cg(t,n,u,r,f,p,c)||e!==null&&e.dependencies!==null&&uu(e.dependencies))?(l||typeof a.UNSAFE_componentWillUpdate!=`function`&&typeof a.componentWillUpdate!=`function`||(typeof a.componentWillUpdate==`function`&&a.componentWillUpdate(r,p,c),typeof a.UNSAFE_componentWillUpdate==`function`&&a.UNSAFE_componentWillUpdate(r,p,c)),typeof a.componentDidUpdate==`function`&&(t.flags|=4),typeof a.getSnapshotBeforeUpdate==`function`&&(t.flags|=1024)):(typeof a.componentDidUpdate!=`function`||o===e.memoizedProps&&f===e.memoizedState||(t.flags|=4),typeof a.getSnapshotBeforeUpdate!=`function`||o===e.memoizedProps&&f===e.memoizedState||(t.flags|=1024),t.memoizedProps=r,t.memoizedState=p),a.props=r,a.state=p,a.context=c,r=u):(typeof a.componentDidUpdate!=`function`||o===e.memoizedProps&&f===e.memoizedState||(t.flags|=4),typeof a.getSnapshotBeforeUpdate!=`function`||o===e.memoizedProps&&f===e.memoizedState||(t.flags|=1024),r=!1)}return a=r,a_(e,t),r=!!(t.flags&128),a||r?(a=t.stateNode,n=r&&typeof n.getDerivedStateFromError!=`function`?null:a.render(),t.flags|=1,e!==null&&r?(t.child=wd(t,e.child,null,i),t.child=wd(t,null,n,i)):Sg(e,t,n,i),t.memoizedState=a.state,e=t.child):e=w_(e,t,i),e}function l_(e,t,n,r){return eu(),t.flags|=256,Sg(e,t,n,r),t.child}var u_={dehydrated:null,treeContext:null,retryLane:0,hydrationErrors:null};function d_(e){return{baseLanes:e,cachePool:sd()}}function f_(e,t,n){return e=e===null?0:e.childLanes&~n,t&&(e|=i2),e}function p_(e,t,n){var r=t.pendingProps,i=!1,a=!!(t.flags&128),o;if((o=a)||(o=e!==null&&e.memoizedState===null?!1:!!(wf.current&2)),o&&(i=!0,t.flags&=-129),o=!!(t.flags&32),t.flags&=-33,e===null){if(X){if(i?yf(t):Sf(),(e=yl)?(e=T8(e,xl),(e=e!==null&&e.data!==`&`?e:null)!==null&&(t.memoizedState={dehydrated:e,treeContext:ul===null?null:{id:dl,overflow:fl},retryLane:536870912,hydrationErrors:null},n=el(e),n.return=t,t.child=n,vl=t,yl=null)):e=null,e===null)throw Cl(t);return t.lanes=ex(e)?32:536870912,null}return a=r.children,r=r.fallback,i?(Sf(),i=t.mode,a=h_({mode:`hidden`,children:a},i),r=Tc(r,i,n,null),a.return=t,r.return=t,a.sibling=r,t.child=a,r=t.child,r.memoizedState=d_(n),r.childLanes=f_(e,o,n),t.memoizedState=u_,e_(null,r)):(yf(t),m_(t,a))}var s=e.memoizedState;if(s!==null){var c=s.dehydrated;if(c!==null)return __(e,t,a,o,r,c,s,n)}return i?(Sf(),i=r.fallback,a=t.mode,s=e.child,c=s.sibling,r=Sc(s,{mode:`hidden`,children:r.children}),r.subtreeFlags=s.subtreeFlags&0x47f00000,c===null?(i=Tc(i,a,n,null),i.flags|=2):i=Sc(c,i),i.return=t,r.return=t,r.sibling=i,t.child=r,e_(null,r),r=t.child,(i=e.child.memoizedState)===null?i=d_(n):((a=i.cachePool)===null?a=sd():(s=vu._currentValue,a=a.parent===s?a:{parent:s,pool:s}),i={baseLanes:i.baseLanes|n,cachePool:a}),r.memoizedState=i,r.childLanes=f_(e,o,n),t.memoizedState=u_,e_(e.child,r)):(yf(t),n=e.child,e=n.sibling,n=Sc(n,{mode:`visible`,children:r.children}),n.return=t,n.sibling=null,e!==null&&((o=t.deletions)===null?(t.deletions=[e],t.flags|=16):o.push(e)),t.child=n,t.memoizedState=null,n)}function m_(e,t){return t=h_({mode:`visible`,children:t},e.mode),t.return=e,e.child=t}function h_(e,t){return e=bc(22,e,null,t),e.lanes=0,e}function g_(e,t,n){return wd(t,e.child,null,n),e=m_(t,t.pendingProps.children),e.flags|=2,t.memoizedState=null,e}function __(e,t,n,r,a,o,s,c){if(n)return t.flags&256?(yf(t),t.flags&=-257,g_(e,t,c)):t.memoizedState===null?(Sf(),o=a.fallback,s=t.mode,a=h_({mode:`visible`,children:a.children},s),o=Tc(o,s,c,null),o.flags|=2,a.return=t,o.return=t,a.sibling=o,t.child=a,wd(t,e.child,null,c),a=t.child,a.memoizedState=d_(c),a.childLanes=f_(e,r,c),t.memoizedState=u_,e_(null,a)):(Sf(),t.child=e.child,t.flags|=128,null);if(yf(t),ex(o)){if(r=o.nextSibling&&o.nextSibling.dataset)var l=r.dgst;return(r=l)!==``&&(a=Error(i(419)),a.stack=``,a.digest=r,Z({value:a,source:null,stack:null})),g_(e,t,c)}if(xg||lu(e,t,c,!1),r=(c&e.childLanes)!==0,xg||r){if(ff.current!==null)return g_(e,t,c);if((r=vy)!==null&&(a=sn(r,c))!==0&&a!==s.retryLane)throw s.retryLane=a,hc(e,a),n4(r,e,a),bg;return E8(o)||m4(),g_(e,t,c)}return E8(o)?(t.flags|=192,t.child=e.child,null):(e=s.treeContext,yl=nx(o.nextSibling),vl=t,X=!0,bl=null,xl=!1,e!==null&&_l(t,e),t=m_(t,a.children),t.flags|=0x8001000,t)}function v_(e,t,n){e.lanes|=t;var r=e.alternate;r!==null&&(r.lanes|=t),su(e.return,t,n)}function y_(e){for(var t=null;e!==null;){var n=e.alternate;n!==null&&ep(n)===null&&(t=e),e=e.sibling}return t}function b_(e,t,n,r,i,a){var o=e.memoizedState;o===null?e.memoizedState={isBackwards:t,rendering:null,renderingStartTime:0,last:r,tail:n,tailMode:i,treeForkCount:a}:(o.isBackwards=t,o.rendering=null,o.renderingStartTime=0,o.last=r,o.tail=n,o.tailMode=i,o.treeForkCount=a)}function x_(e){var t=e.child;for(e.child=null;t!==null;){var n=t.sibling;t.sibling=e.child,e.child=t,t=n}}function S_(e,t,n){var r=t.pendingProps,i=r.revealOrder,a=r.tail;r=r.children;var o=wf.current;if(t.flags&128)return Tf(t,o),null;var s=!!(o&2);if(s?(o=o&1|2,t.flags|=128):o&=1,Tf(t,o),i===`backwards`&&e!==null?(x_(e),Sg(e,t,r,n),x_(e)):Sg(e,t,r,n),r=X?sl:0,!s&&e!==null&&e.flags&128)e:for(e=t.child;e!==null;){if(e.tag===13)e.memoizedState!==null&&v_(e,n,t);else if(e.tag===19)v_(e,n,t);else if(e.child!==null){e.child.return=e,e=e.child;continue}if(e===t)break;for(;e.sibling===null;){if(e.return===null||e.return===t)break e;e=e.return}e.sibling.return=e.return,e=e.sibling}switch(i){case`backwards`:(n=y_(t.child))===null?(i=t.child,t.child=null):(i=n.sibling,n.sibling=null,x_(t)),b_(t,!0,i,null,a,r);break;case`unstable_legacy-backwards`:for(n=null,i=t.child,t.child=null;i!==null;){if((e=i.alternate)!==null&&ep(e)===null){t.child=i;break}e=i.sibling,i.sibling=n,n=i,i=e}b_(t,!0,n,null,a,r);break;case`together`:b_(t,!1,null,null,void 0,r);break;case`independent`:t.memoizedState=null;break;default:(n=y_(t.child))===null?(i=t.child,t.child=null):(i=n.sibling,n.sibling=null),b_(t,!1,i,n,a,r)}return t.child}function C_(e,t,n){var r=t.pendingProps;return au(t,t.type,r.value),Sg(e,t,r.children,n),t.child}function w_(e,t,n){if(e!==null&&(t.dependencies=e.dependencies),t2|=t.lanes,(n&t.childLanes)===0){if(e!==null){if(lu(e,t,n,!1),(n&t.childLanes)===0)return null}else return null}if(e!==null&&t.child!==e.child)throw Error(i(153));if(t.child!==null){for(e=t.child,n=Sc(e,e.pendingProps),t.child=n,n.return=t;e.sibling!==null;)e=e.sibling,n=n.sibling=Sc(e,e.pendingProps),n.return=t;n.sibling=null}return t.child}function T_(e,t){return(e.lanes&t)!==0||!!((e=e.dependencies)!==null&&uu(e))}function E_(e,t,n){switch(t.tag){case 3:he(t,t.stateNode.containerInfo),au(t,vu,e.memoizedState.cache),eu();break;case 27:case 5:_e(t);break;case 4:he(t,t.stateNode.containerInfo);break;case 10:au(t,t.type,t.memoizedProps.value);break;case 31:if(t.memoizedState!==null)return t.flags|=128,bf(t),null;break;case 13:var r=t.memoizedState;if(r!==null){if(r.dehydrated!==null)return yf(t),t.flags|=128,null;r=lu(e,t,n,!1);var i=t.child.childLanes;return r||(n&i)!==0?p_(e,t,n):(yf(t),(e=w_(e,t,n))===null?null:e.sibling)}yf(t);break;case 19:if(t.flags&128)return S_(e,t,n);if(i=!!(e.flags&128),r=(n&t.childLanes)!==0,r||=(lu(e,t,n,!1),(n&t.childLanes)!==0),i){if(r)return S_(e,t,n);t.flags|=128}if((i=t.memoizedState)!==null&&(i.rendering=null,i.tail=null,i.lastEffect=null),Tf(t,wf.current),r)break;return null;case 22:return t.lanes=0,Eg(e,t,n,t.pendingProps);case 24:au(t,vu,e.memoizedState.cache)}return w_(e,t,n)}function e1(e,t,n){if(e!==null){if(e.memoizedProps!==t.pendingProps)xg=!0;else{if(!T_(e,n)&&!(t.flags&128))return xg=!1,E_(e,t,n);xg=!!(e.flags&131072)}}else xg=!1,X&&t.flags&1048576&&ml(t,sl,t.index);switch(t.lanes=0,t.tag){case 16:e:{var r=t.pendingProps;if(e=md(t.elementType),t.type=e,typeof e==`function`)xc(e)?(r=ug(e,r),t.tag=1,t=c_(null,t,e,r,n)):(t.tag=0,t=o_(null,t,e,r,n));else{if(e!=null){var a=e.$$typeof;if(a===ee){t.tag=11,t=Cg(null,t,e,r,n);break e}if(a===ne){t.tag=14,t=wg(null,t,e,r,n);break e}if(a===P){t.tag=10,t.type=e,t=C_(null,t,n);break e}}throw t=ce(e)||e,Error(i(306,t,``))}}return t;case 0:return o_(e,t,t.type,t.pendingProps,n);case 1:return r=t.type,a=ug(r,t.pendingProps),c_(e,t,r,a,n);case 3:e:{if(he(t,t.stateNode.containerInfo),e===null)throw Error(i(387));r=t.pendingProps;var o=t.memoizedState;a=o.element,tf(e,t),lf(t,r,null,n);var s=t.memoizedState;if(r=s.cache,au(t,vu,r),r!==o.cache&&cu(t,[vu],n,!0),cf(),r=s.element,o.isDehydrated){if(o={element:r,isDehydrated:!1,cache:s.cache},t.updateQueue.baseState=o,t.memoizedState=o,t.flags&256){t=l_(e,t,r,n);break e}if(r!==a){a=rl(Error(i(424)),t),Z(a),t=l_(e,t,r,n);break e}for(e=(e=t.stateNode.containerInfo).nodeType===9?e.body:e.nodeName===`HTML`?e.ownerDocument.body:e,yl=nx(e.firstChild),vl=t,X=!0,bl=null,xl=!0,n=Td(t,null,r,n),t.child=n;n;)n.flags=n.flags&-3|0x8001000,n=n.sibling}else{if(eu(),r===a){t=w_(e,t,n);break e}Sg(e,t,r,n)}t=t.child}return t;case 26:return a_(e,t),e===null?(n=gx(t.type,null,t.pendingProps,null))?t.memoizedState=n:X||(t.stateNode=ob(t.type,t.pendingProps,me.current,t)):t.memoizedState=gx(t.type,e.memoizedProps,t.pendingProps,e.memoizedState),null;case 27:return _e(t),e===null&&X&&(r=t.stateNode=sx(t.type,t.pendingProps,me.current),vl=t,xl=!0,a=yl,hb(t.type)?(rx=a,yl=nx(r.firstChild)):yl=a),Sg(e,t,t.pendingProps.children,n),a_(e,t),e===null&&(t.flags|=4194304),t.child;case 5:return e===null&&X&&((a=r=yl)&&((r=C8(r,t.type,t.pendingProps,xl))===null?a=!1:(t.stateNode=r,vl=t,yl=nx(r.firstChild),xl=!1,a=!0)),a||Cl(t)),_e(t),a=t.type,o=t.pendingProps,s=e===null?null:e.memoizedProps,r=o.children,sb(a,o)?r=null:s!==null&&sb(a,s)&&(t.flags|=32),t.memoizedState!==null&&(a=pp(e,t,gp,null,null,n),_5._currentValue=a),a_(e,t),Sg(e,t,r,n),t.child;case 6:return e===null&&X&&((e=n=yl)&&((n=w8(n,t.pendingProps,xl))===null?e=!1:(t.stateNode=n,vl=t,yl=null,e=!0)),e||Cl(t)),null;case 13:return p_(e,t,n);case 4:return he(t,t.stateNode.containerInfo),r=t.pendingProps,e===null?t.child=wd(t,null,r,n):Sg(e,t,r,n),t.child;case 11:return Cg(e,t,t.type,t.pendingProps,n);case 7:return r=t.pendingProps,a_(e,t),Sg(e,t,r,n),t.child;case 8:case 12:return Sg(e,t,t.pendingProps.children,n),t.child;case 10:return C_(e,t,n);case 9:return a=t.type._context,r=t.pendingProps.children,du(t),a=fu(a),r=r(a),t.flags|=1,Sg(e,t,r,n),t.child;case 14:return wg(e,t,t.type,t.pendingProps,n);case 15:return Tg(e,t,t.type,t.pendingProps,n);case 19:return S_(e,t,n);case 31:return i_(e,t,n);case 22:return Eg(e,t,n,t.pendingProps);case 24:return du(t),r=fu(vu),e===null?((a=ad())===null&&(a=vy,o=yu(),a.pooledCache=o,o.refCount++,o!==null&&(a.pooledCacheLanes|=n),a=o),t.memoizedState={parent:r,cache:a},ef(t),au(t,vu,a)):((e.lanes&n)!==0&&(tf(e,t),lf(t,null,null,n),cf()),a=e.memoizedState,o=t.memoizedState,a.parent===r?(r=o.cache,au(t,vu,r),r!==a.cache&&cu(t,[vu],n,!0)):(a={parent:r,cache:r},t.memoizedState=a,t.lanes===0&&(t.memoizedState=t.updateQueue.baseState=a),au(t,vu,r))),Sg(e,t,t.pendingProps.children,n),t.child;case 30:return t.stateNode===null&&(t.stateNode={autoName:null,paired:null,clones:null,ref:null}),(r=t.pendingProps).name!=null&&r.name!==`auto`?t.flags|=e===null?18882560:18874368:X&&hl(t),e!==null&&e.memoizedProps.name!==r.name?t.flags|=4194816:a_(e,t),Sg(e,t,r.children,n),t.child;case 29:throw t.pendingProps}throw Error(i(156,t.tag))}function t1(e){e.flags|=4}function n1(e,t,n,r,i){var a;if((a=!!(e.mode&32))&&(a=n===null?i5(t,r):i5(t,r)&&(r.src!==n.src||r.srcSet!==n.srcSet)),a){if(e.flags|=16777216,(i&335544128)===i){if(e.stateNode.complete)e.flags|=8192;else if(d4())e.flags|=8192;else throw hd=dd,ld}}else e.flags&=-16777217}function r1(e,t){if(t.type!==`stylesheet`||t.state.loading&4)e.flags&=-16777217;else if(e.flags|=16777216,!a5(t)){if(d4())e.flags|=8192;else throw hd=dd,ld}}function i1(e,t){t!==null&&(e.flags|=4),e.flags&16384&&(t=e.tag===22?536870912:en(),e.lanes|=t,a2|=t)}function a1(e,t){if(!X)switch(e.tailMode){case`visible`:break;case`collapsed`:for(var n=e.tail,r=null;n!==null;)n.alternate!==null&&(r=n),n=n.sibling;r===null?t||e.tail===null?e.tail=null:e.tail.sibling=null:r.sibling=null;break;default:for(t=e.tail,n=null;t!==null;)t.alternate!==null&&(n=t),t=t.sibling;n===null?e.tail=null:n.sibling=null}}function o1(e){var t=e.alternate!==null&&e.alternate.child===e.child,n=0,r=0;if(t)for(var i=e.child;i!==null;)n|=i.lanes|i.childLanes,r|=i.subtreeFlags&0x47f00000,r|=i.flags&0x47f00000,i.return=e,i=i.sibling;else for(i=e.child;i!==null;)n|=i.lanes|i.childLanes,r|=i.subtreeFlags,r|=i.flags,i.return=e,i=i.sibling;return e.subtreeFlags|=r,e.childLanes=n,t}function s1(e,t,n){var r=t.pendingProps;switch(gl(t),t.tag){case 16:case 15:case 0:case 11:case 7:case 8:case 12:case 9:case 14:case 1:return o1(t),null;case 3:return n=t.stateNode,r=null,e!==null&&(r=e.memoizedState.cache),t.memoizedState.cache!==r&&(t.flags|=2048),ou(vu),ge(),n.pendingContext&&(n.context=n.pendingContext,n.pendingContext=null),(e===null||e.child===null)&&(El(t)?t1(t):e===null||e.memoizedState.isDehydrated&&!(t.flags&256)||(t.flags|=1024,tu())),o1(t),null;case 26:var a=t.type,o=t.memoizedState;return e===null?(t1(t),o===null?(o1(t),n1(t,a,null,r,n)):(o1(t),r1(t,o))):o?o===e.memoizedState?(o1(t),t.flags&=-16777217):(t1(t),o1(t),r1(t,o)):((e=e.memoizedProps)!==r&&t1(t),o1(t),n1(t,a,e,r,n)),null;case 27:if(ve(t),n=me.current,a=t.type,e!==null&&t.stateNode!=null)e.memoizedProps!==r&&t1(t);else{if(!r){if(t.stateNode===null)throw Error(i(166));return o1(t),t.subtreeFlags&=-33554433,null}e=fe.current,El(t)?wl(t,e):(e=sx(a,r,n),t.stateNode=e,t1(t))}return o1(t),t.subtreeFlags&=-33554433,null;case 5:if(ve(t),a=t.type,e!==null&&t.stateNode!=null)e.memoizedProps!==r&&t1(t);else{if(!r){if(t.stateNode===null)throw Error(i(166));return o1(t),t.subtreeFlags&=-33554433,null}if(o=fe.current,El(t))wl(t,o);else{var s=rb(me.current);switch(o){case 1:o=s.createElementNS(`http://www.w3.org/2000/svg`,a);break;case 2:o=s.createElementNS(`http://www.w3.org/1998/Math/MathML`,a);break;default:switch(a){case`svg`:o=s.createElementNS(`http://www.w3.org/2000/svg`,a);break;case`math`:o=s.createElementNS(`http://www.w3.org/1998/Math/MathML`,a);break;case`script`:o=s.createElement(`div`),o.innerHTML=`<script><\/script>`,o=o.removeChild(o.firstChild);break;case`select`:o=typeof r.is==`string`?s.createElement(`select`,{is:r.is}):s.createElement(`select`),r.multiple?o.multiple=!0:r.size&&(o.size=r.size);break;default:o=typeof r.is==`string`?s.createElement(a,{is:r.is}):s.createElement(a)}}o[pn]=t,o[mn]=r;e:for(s=t.child;s!==null;){if(s.tag===5||s.tag===6)o.appendChild(s.stateNode);else if(s.tag!==4&&s.tag!==27&&s.child!==null){s.child.return=s,s=s.child;continue}if(s===t)break;for(;s.sibling===null;){if(s.return===null||s.return===t)break e;s=s.return}s.sibling.return=s.return,s=s.sibling}switch(t.stateNode=o,C6(o,a,r),a){case`button`:case`input`:case`select`:case`textarea`:r=!!r.autoFocus;break;case`img`:r=!0;break;default:r=!1}r&&t1(t)}}return o1(t),t.subtreeFlags&=-33554433,n1(t,t.type,e===null?null:e.memoizedProps,t.pendingProps,n),null;case 6:if(e&&t.stateNode!=null)e.memoizedProps!==r&&t1(t);else{if(typeof r!=`string`&&t.stateNode===null)throw Error(i(166));if(e=me.current,El(t)){if(e=t.stateNode,n=t.memoizedProps,r=null,(a=vl)!==null)switch(a.tag){case 27:case 5:r=a.memoizedProps}e[pn]=t,(e=!!(e.nodeValue===n||r!==null&&!0===r.suppressHydrationWarning||b6(e.nodeValue,n)))||Cl(t,!0)}else e=rb(e).createTextNode(r),e[pn]=t,t.stateNode=e}return o1(t),null;case 31:if(n=t.memoizedState,e===null||e.memoizedState!==null){if(r=El(t),n!==null){if(e===null){if(!r)throw Error(i(318));if(e=t.memoizedState,!(e=e===null?null:e.dehydrated))throw Error(i(557));e[pn]=t}else eu(),!(t.flags&128)&&(t.memoizedState=null),t.flags|=4;o1(t),e=!1}else n=tu(),e!==null&&e.memoizedState!==null&&(e.memoizedState.hydrationErrors=n),e=!0;if(!e)return t.flags&256?(Cf(t),t):(Cf(t),null);if(t.flags&128)throw Error(i(558))}return o1(t),null;case 13:if(r=t.memoizedState,e===null||e.memoizedState!==null&&e.memoizedState.dehydrated!==null){if(a=El(t),r!==null&&r.dehydrated!==null){if(e===null){if(!a)throw Error(i(318));if(a=t.memoizedState,!(a=a===null?null:a.dehydrated))throw Error(i(317));a[pn]=t}else eu(),!(t.flags&128)&&(t.memoizedState=null),t.flags|=4;o1(t),a=!1}else a=tu(),e!==null&&e.memoizedState!==null&&(e.memoizedState.hydrationErrors=a),a=!0;if(!a)return t.flags&256?(Cf(t),t):(Cf(t),null)}return Cf(t),t.flags&128?(t.lanes=n,t):(n=r!==null,e=e!==null&&e.memoizedState!==null,n&&(r=t.child,a=null,r.alternate!==null&&r.alternate.memoizedState!==null&&r.alternate.memoizedState.cachePool!==null&&(a=r.alternate.memoizedState.cachePool.pool),o=null,r.memoizedState!==null&&r.memoizedState.cachePool!==null&&(o=r.memoizedState.cachePool.pool),o!==a&&(r.flags|=2048)),n!==e&&n&&(t.child.flags|=8192),i1(t,t.updateQueue),o1(t),null);case 4:return ge(),e===null&&u6(t.stateNode.containerInfo),t.flags|=67108864,o1(t),null;case 10:return ou(t.type),o1(t),null;case 19:if(Ef(t),(r=t.memoizedState)===null)return o1(t),null;if(a=!!(t.flags&128),(o=r.rendering)===null){if(a)a1(r,!1);else{if(e2!==0||e!==null&&e.flags&128)for(e=t.child;e!==null;){if((o=ep(e))!==null){for(t.flags|=128,a1(r,!1),e=o.updateQueue,t.updateQueue=e,i1(t,e),t.subtreeFlags=0,e=n,n=t.child;n!==null;)Cc(n,e),n=n.sibling;return Tf(t,wf.current&1|2),X&&pl(t,r.treeForkCount),t.child}e=e.sibling}r.tail!==null&&it()>d2&&(t.flags|=128,a=!0,a1(r,!1),t.lanes=4194304)}}else{if(!a){if((e=ep(o))!==null){if(t.flags|=128,a=!0,e=e.updateQueue,t.updateQueue=e,i1(t,e),a1(r,!0),r.tail===null&&r.tailMode!==`collapsed`&&r.tailMode!==`visible`&&!o.alternate&&!X)return o1(t),null}else 2*it()-r.renderingStartTime>d2&&n!==536870912&&(t.flags|=128,a=!0,a1(r,!1),t.lanes=4194304)}r.isBackwards?(o.sibling=t.child,t.child=o):((e=r.last)===null?t.child=o:e.sibling=o,r.last=o)}if(r.tail!==null){e=r.tail;e:{for(n=e;n!==null;){if(n.alternate!==null){n=!1;break e}n=n.sibling}n=!0}return r.rendering=e,r.tail=e.sibling,r.renderingStartTime=it(),e.sibling=null,o=wf.current,o=a?o&1|2:o&1,r.tailMode===`visible`||r.tailMode===`collapsed`||!n||X?Tf(t,o):(n=o,G(_f,t),G(wf,n),vf===null&&(vf=t)),X&&pl(t,r.treeForkCount),e}return o1(t),null;case 22:case 23:return Cf(t),gf(),r=t.memoizedState!==null,e===null?r&&(t.flags|=8192):e.memoizedState!==null!==r&&(t.flags|=8192),r?n&536870912&&!(t.flags&128)&&(o1(t),t.subtreeFlags&6&&(t.flags|=8192)):o1(t),(n=t.updateQueue)!==null&&i1(t,n.retryQueue),n=null,e!==null&&e.memoizedState!==null&&e.memoizedState.cachePool!==null&&(n=e.memoizedState.cachePool.pool),r=null,t.memoizedState!==null&&t.memoizedState.cachePool!==null&&(r=t.memoizedState.cachePool.pool),r!==n&&(t.flags|=2048),e!==null&&W(id),null;case 24:return n=null,e!==null&&(n=e.memoizedState.cache),t.memoizedState.cache!==n&&(t.flags|=2048),ou(vu),o1(t),null;case 25:return null;case 30:return t.flags|=33554432,o1(t),null}throw Error(i(156,t.tag))}function c1(e,t){switch(gl(t),t.tag){case 1:return(e=t.flags)&65536?(t.flags=e&-65537|128,t):null;case 3:return ou(vu),ge(),(e=t.flags)&65536&&!(e&128)?(t.flags=e&-65537|128,t):null;case 26:case 27:case 5:return ve(t),null;case 31:if(t.memoizedState!==null){if(Cf(t),t.alternate===null)throw Error(i(340));eu()}return(e=t.flags)&65536?(t.flags=e&-65537|128,t):null;case 13:if(Cf(t),(e=t.memoizedState)!==null&&e.dehydrated!==null){if(t.alternate===null)throw Error(i(340));eu()}return(e=t.flags)&65536?(t.flags=e&-65537|128,t):null;case 19:return Ef(t),(e=t.flags)&65536?(t.flags=e&-65537|128,(e=t.memoizedState)!==null&&(e.rendering=null,e.tail=null),t.flags|=4,t):null;case 4:return ge(),null;case 10:return ou(t.type),null;case 22:case 23:return Cf(t),gf(),e!==null&&W(id),(e=t.flags)&65536?(t.flags=e&-65537|128,t):null;case 24:return ou(vu),null;default:return null}}function l1(e,t){switch(gl(t),t.tag){case 3:ou(vu),ge();break;case 26:case 27:case 5:ve(t);break;case 4:ge();break;case 31:t.memoizedState!==null&&Cf(t);break;case 13:Cf(t);break;case 19:Ef(t);break;case 10:ou(t.type);break;case 22:case 23:Cf(t),gf(),e!==null&&W(id);break;case 24:ou(vu)}}function u1(e,t){try{var n=t.updateQueue,r=n===null?null:n.lastEffect;if(r!==null){var i=r.next;n=i;do{if((n.tag&e)===e){r=void 0;var a=n.create,o=n.inst;r=a(),o.destroy=r}n=n.next}while(n!==i)}}catch(e){c3(t,t.return,e)}}function d1(e,t,n){try{var r=t.updateQueue,i=r===null?null:r.lastEffect;if(i!==null){var a=i.next;r=a;do{if((r.tag&e)===e){var o=r.inst,s=o.destroy;if(s!==void 0){o.destroy=void 0,i=t;var c=n,l=s;try{l()}catch(e){c3(i,c,e)}}}r=r.next}while(r!==a)}}catch(e){c3(t,t.return,e)}}function f1(e){var t=e.updateQueue;if(t!==null){var n=e.stateNode;try{df(t,n)}catch(t){c3(e,e.return,t)}}}function p1(e,t,n){n.props=ug(e.type,e.memoizedProps),n.state=e.memoizedState;try{n.componentWillUnmount()}catch(n){c3(e,t,n)}}function m1(e,t){try{var n=e.ref;if(n!==null){switch(e.tag){case 26:case 27:case 5:var r=e.stateNode;break;case 30:var i=e.stateNode,a=ac(e.memoizedProps,i);(i.ref===null||i.ref.name!==a)&&(i.ref=e8(a)),r=i.ref;break;case 7:if(e.stateNode===null){var o=new t8(e);p(e.child,!1,v8,o,void 0,void 0),e.stateNode=o}r=e.stateNode;break;default:r=e.stateNode}typeof n==`function`?e.refCleanup=n(r):n.current=r}}catch(n){c3(e,t,n)}}function h1(e,t){var n=e.ref,r=e.refCleanup;if(n!==null){if(typeof r==`function`)try{r()}catch(n){c3(e,t,n)}finally{e.refCleanup=null,(e=e.alternate)!=null&&(e.refCleanup=null)}else if(typeof n==`function`)try{n(null)}catch(n){c3(e,t,n)}else n.current=null}}function g1(e,t){if((e.tag===5||e.tag===27||e.tag===6)&&e.alternate===null&&t!==null)for(var n=0;n<t.length;n++)b8(e.stateNode,t[n])}function _1(e){for(var t=e.return;t!==null&&(b1(t)&&b8(e.stateNode,t.stateNode),!y1(t));)t=t.return}function v1(e){for(var t=e.return;t!==null&&(b1(t)&&x8(e.stateNode,t.stateNode),!y1(t));)t=t.return}function y1(e){return e.tag===5||e.tag===3||e.tag===27}function b1(e){return e&&e.tag===7&&e.stateNode!==null}function x1(e){var t=e.type,n=e.memoizedProps,r=e.stateNode;try{switch(t){case`button`:case`input`:case`select`:case`textarea`:n.autoFocus&&r.focus();break;case`img`:n.src?r.src=n.src:n.srcSet&&(r.srcset=n.srcSet)}}catch(t){c3(e,e.return,t)}}function S1(e,t,n){try{var r=e.stateNode;T6(r,e.type,n,t),r[mn]=t}catch(t){c3(e,e.return,t)}}function C1(e){return e.tag===5||e.tag===3||e.tag===26||e.tag===27&&hb(e.type)||e.tag===4}function w1(e){e:for(;;){for(;e.sibling===null;){if(e.return===null||C1(e.return))return null;e=e.return}for(e.sibling.return=e.return,e=e.sibling;e.tag!==5&&e.tag!==6&&e.tag!==18;){if(e.tag===27&&hb(e.type)||e.flags&2||e.child===null||e.tag===4)continue e;e.child.return=e,e=e.child}if(!(e.flags&2))return e.stateNode}}function T1(e,t,n,r){var i=e.tag;if(i===5||i===6)i=e.stateNode,t?(n.nodeType===9?n.body:n.nodeName===`HTML`?n.ownerDocument.body:n).insertBefore(i,t):((t=n.nodeType===9?n.body:n.nodeName===`HTML`?n.ownerDocument.body:n).appendChild(i),(n=n._reactRootContainer)!=null||t.onclick!==null||(t.onclick=li)),g1(e,r),ur=!0;else if(i!==4&&(i===27&&(g1(e,r),r=null,hb(e.type)&&(n=e.stateNode,t=null)),(e=e.child)!==null))for(T1(e,t,n,r),e=e.sibling;e!==null;)T1(e,t,n,r),e=e.sibling}function E1(e,t,n,r){var i=e.tag;if(i===5||i===6)i=e.stateNode,t?n.insertBefore(i,t):n.appendChild(i),g1(e,r),ur=!0;else if(i!==4&&(i===27&&(g1(e,r),r=null,hb(e.type)&&(n=e.stateNode)),(e=e.child)!==null))for(E1(e,t,n,r),e=e.sibling;e!==null;)E1(e,t,n,r),e=e.sibling}function e0(e){var t=e.stateNode,n=e.memoizedProps;try{for(var r=e.type,i=t.attributes;i.length;)t.removeAttributeNode(i[0]);C6(t,r,n),t[pn]=e,t[mn]=n}catch(t){c3(e,e.return,t)}}var t0=!1,n0=null;function r0(e){(e.tag===30||e.subtreeFlags&33554432)&&(t0=!0)}var i0=null;function a0(){var e=i0;return i0=null,e}var o0=0;function s0(e,t,n,r,i){return o0=0,c0(e.child,t,n,r,i)}function c0(e,t,n,r,i){for(var a=!1;e!==null;){if(e.tag===5){var o=e.stateNode;if(r!==null){var s=xb(o);r.push(s),s.view&&(a=!0)}else a||xb(o).view&&(a=!0);t0=!0,vb(o,o0===0?t:t+`_`+o0,n),o0++}else e.tag===22&&e.memoizedState!==null||e.tag===30&&i||c0(e.child,t,n,r,i)&&(a=!0);e=e.sibling}return a}function l0(e,t){for(;e!==null;)e.tag===5?yb(e.stateNode,e.memoizedProps):e.tag===22&&e.memoizedState!==null||e.tag===30&&t||l0(e.child,t),e=e.sibling}function u0(e){if(e.subtreeFlags&18874368)for(e=e.child;e!==null;){if((e.tag!==22||e.memoizedState===null)&&(u0(e),e.tag===30&&e.flags&18874368&&e.stateNode.paired)){var t=e.memoizedProps;if(t.name==null||t.name===`auto`)throw Error(i(544));var n=t.name;(t=sc(t.default,t.share))!==`none`&&(s0(e,n,t,null,!1)||l0(e.child,!1))}e=e.sibling}}function d0(e,t){if(e.tag===30){var n=e.stateNode,r=e.memoizedProps,i=ac(r,n),a=sc(r.default,n.paired?r.share:r.enter);a===`none`?u0(e):s0(e,i,a,null,!1)?(u0(e),n.paired||t||t4(e,r.onEnter)):l0(e.child,!1)}else if(e.subtreeFlags&33554432)for(e=e.child;e!==null;)d0(e,t),e=e.sibling;else u0(e)}function f0(e){if(n0!==null&&n0.size!==0){var t=n0;if(e.subtreeFlags&18874368)for(e=e.child;e!==null;){if(e.tag!==22||e.memoizedState===null){if(e.tag===30&&e.flags&18874368){var n=e.memoizedProps,r=n.name;if(r!=null&&r!==`auto`){var i=t.get(r);if(i!==void 0){var a=sc(n.default,n.share);if(a!==`none`&&(s0(e,r,a,null,!1)?(a=e.stateNode,i.paired=a,a.paired=i,t4(e,n.onShare)):l0(e.child,!1)),t.delete(r),t.size===0)break}}}f0(e)}e=e.sibling}}}function p0(e){if(e.tag===30){var t=e.memoizedProps,n=ac(t,e.stateNode),r=n0===null?void 0:n0.get(n),i=sc(t.default,r===void 0?t.exit:t.share);i!==`none`&&(s0(e,n,i,null,!1)?r===void 0?t4(e,t.onExit):(i=e.stateNode,r.paired=i,i.paired=r,n0.delete(n),t4(e,t.onShare)):l0(e.child,!1)),n0!==null&&f0(e)}else if(e.subtreeFlags&33554432)for(e=e.child;e!==null;)p0(e),e=e.sibling;else n0!==null&&f0(e)}function m0(e){for(e=e.child;e!==null;){if(e.tag===30){var t=e.memoizedProps,n=ac(t,e.stateNode);t=sc(t.default,t.update),e.flags&=-5,t!==`none`&&s0(e,n,t,e.memoizedState=[],!1)}else e.subtreeFlags&33554432&&m0(e);e=e.sibling}}function h0(e){if(e.subtreeFlags&18874368)for(e=e.child;e!==null;){if(e.tag!==22||e.memoizedState===null){if(e.tag===30&&e.flags&18874368){var t=e.stateNode;t.paired!==null&&(t.paired=null,l0(e.child,!1))}h0(e)}e=e.sibling}}function g0(e){if(e.tag===30)e.stateNode.paired=null,l0(e.child,!1),h0(e);else if(e.subtreeFlags&33554432)for(e=e.child;e!==null;)g0(e),e=e.sibling;else h0(e)}function _0(e){for(e=e.child;e!==null;)e.tag===30?l0(e.child,!1):e.subtreeFlags&33554432&&_0(e),e=e.sibling}function v0(e,t,n,r,i,a,o){for(var s=!1;t!==null;){if(t.tag===5){var c=t.stateNode;if(a!==null&&o0<a.length){var l=a[o0],u=xb(c);(l.view||u.view)&&(s=!0);var d;if(d=!(e.flags&4)){if(u.clip)d=!0;else{d=l.rect;var f=u.rect;d=d.y!==f.y||d.x!==f.x||d.height!==f.height||d.width!==f.width}}d&&(e.flags|=4),u.abs?u=!l.abs:(l=l.rect,u=u.rect,u=l.height!==u.height||l.width!==u.width),u&&(e.flags|=32)}else e.flags|=32;e.flags&4&&vb(c,o0===0?n:n+`_`+o0,i),s&&e.flags&4||(i0===null&&(i0=[]),i0.push(c,o0===0?r:r+`_`+o0,t.memoizedProps)),o0++}else(t.tag!==22||t.memoizedState===null)&&(t.tag===30&&o?e.flags|=t.flags&32:v0(e,t.child,n,r,i,a,o)&&(s=!0));t=t.sibling}return s}function y0(e,t){for(e=e.child;e!==null;){if(e.tag===30){var n=e.memoizedProps,r=e.stateNode,i=ac(n,r),a=sc(n.default,n.update);if(t){r=r.clones;var o=r===null?null:r.map(Sb)}else o=e.memoizedState,e.memoizedState=null;r=e;var s=e.child;o0=0,i=v0(r,s,i,i,a,o,!1),e.flags&4&&i&&(t||t4(e,n.onUpdate))}else e.subtreeFlags&33554432&&y0(e,t);e=e.sibling}}var b0=!1,x0=!1,S0=!1,C0=!1,w0=typeof WeakSet==`function`?WeakSet:Set,T0=null,E0=!1,ev=!1,tv=!1,nv=!1;function rv(e,t,n){if(e=e.containerInfo,tb=T5,e=cs(e),ls(e)){if(`selectionStart`in e)var r={start:e.selectionStart,end:e.selectionEnd};else e:{r=(r=e.ownerDocument)&&r.defaultView||window;var i=r.getSelection&&r.getSelection();if(i&&i.rangeCount!==0){r=i.anchorNode;var a=i.anchorOffset,o=i.focusNode;i=i.focusOffset;try{r.nodeType,o.nodeType}catch{r=null;break e}var s=0,c=-1,l=-1,u=0,d=0,f=e,p=null;t:for(;;){for(var m;f!==r||a!==0&&f.nodeType!==3||(c=s+a),f!==o||i!==0&&f.nodeType!==3||(l=s+i),f.nodeType===3&&(s+=f.nodeValue.length),(m=f.firstChild)!==null;)p=f,f=m;for(;;){if(f===e)break t;if(p===r&&++u===a&&(c=s),p===o&&++d===i&&(l=s),(m=f.nextSibling)!==null)break;f=p,p=f.parentNode}f=m}r=c===-1||l===-1?null:{start:c,end:l}}else r=null}r||={start:0,end:0}}else r=null;for(nb={focusedElem:e,selectionRange:r},T5=!1,n=(n&335544064)===n,T0=t,t=n?9270:1024;T0!==null;){if(e=T0,n&&(r=e.deletions)!==null)for(a=0;a<r.length;a++)n&&p0(r[a]);if(e.alternate===null&&e.flags&2)n&&r0(e),iv(n);else{if(e.tag===22){if(r=e.alternate,e.memoizedState!==null){r!==null&&r.memoizedState===null&&n&&p0(r),iv(n);continue}if(r!==null&&r.memoizedState!==null){n&&r0(e),iv(n);continue}}r=e.child,(e.subtreeFlags&t)!==0&&r!==null?(r.return=e,T0=r):(n&&m0(e),iv(n))}}n0=null}function iv(e){for(;T0!==null;){var t=T0,n=e,r=t.alternate,a=t.flags;switch(t.tag){case 0:case 11:case 15:break;case 1:if(a&1024&&r!==null){n=void 0,a=r.memoizedProps,r=r.memoizedState;var o=t.stateNode;try{var s=ug(t.type,a);n=o.getSnapshotBeforeUpdate(s,r),o.__reactInternalSnapshotBeforeUpdate=n}catch(e){c3(t,t.return,e)}}break;case 3:if(a&1024){if(r=t.stateNode.containerInfo,(n=r.nodeType)===9)S8(r);else if(n===1)switch(r.nodeName){case`HEAD`:case`HTML`:case`BODY`:S8(r);break;default:r.textContent=``}}break;case 5:case 26:case 27:case 6:case 4:case 17:break;case 30:n&&r!==null&&(n=ac(r.memoizedProps,r.stateNode),a=t.memoizedProps,(a=sc(a.default,a.update))!==`none`&&s0(r,n,a,r.memoizedState=[],!0));break;default:if(a&1024)throw Error(i(163))}if((r=t.sibling)!==null){r.return=t.return,T0=r;break}T0=t.return}}function av(e,t,n){var r=n.flags;switch(n.tag){case 0:case 11:case 15:Tv(e,n),r&4&&u1(5,n);break;case 1:if(Tv(e,n),r&4){if(e=n.stateNode,t===null)try{e.componentDidMount()}catch(e){c3(n,n.return,e)}else{var i=ug(n.type,t.memoizedProps);t=t.memoizedState;try{e.componentDidUpdate(i,t,e.__reactInternalSnapshotBeforeUpdate)}catch(e){c3(n,n.return,e)}}}r&64&&f1(n),r&512&&m1(n,n.return);break;case 3:if(Tv(e,n),r&64&&(e=n.updateQueue)!==null){if(t=null,n.child!==null)switch(n.child.tag){case 27:case 5:case 1:t=n.child.stateNode}try{df(e,t)}catch(e){c3(n,n.return,e)}}break;case 27:t===null&&r&4&&e0(n);case 26:case 5:Tv(e,n),t===null&&r&4&&x1(n),r&512&&m1(n,n.return);break;case 12:Tv(e,n);break;case 31:Tv(e,n),r&4&&mv(e,n);break;case 13:Tv(e,n),r&4&&hv(e,n),r&64&&(e=n.memoizedState)!==null&&(e=e.dehydrated)!==null&&(n=f3.bind(null,n),tx(e,n));break;case 22:if(!(r=n.memoizedState!==null||b0)){var a=t!==null&&t.memoizedState!==null||x0;t=b0,i=x0,b0=r,(x0=a)&&!i?(r=2,n.subtreeFlags&8772&&(r|=1),ey(e,n,r)):Tv(e,n),b0=t,x0=i}break;case 30:Tv(e,n),r&512&&m1(n,n.return);break;case 7:r&512&&m1(n,n.return);default:Tv(e,n)}}function ov(e,t){for(e=e.child;e!==null;)sv(e,t),e=e.sibling}function sv(e,t){switch(e.tag){case 5:case 26:try{var n=e.stateNode;if(t){var r=n.style;typeof r.setProperty==`function`?r.setProperty(`display`,`none`,`important`):r.display=`none`}else{var i=e.stateNode,a=e.memoizedProps.style,o=a!=null&&a.hasOwnProperty(`display`)?a.display:null;i.style.display=o==null||typeof o==`boolean`?``:(``+o).trim()}}catch(t){c3(e,e.return,t)}cv(e,t);break;case 6:try{e.stateNode.nodeValue=t?``:e.memoizedProps,ur=!0}catch(t){c3(e,e.return,t)}break;case 18:try{var s=e.stateNode;t?_b(s,!0):_b(e.stateNode,!1)}catch(t){c3(e,e.return,t)}break;case 22:case 23:e.memoizedState===null&&ov(e,t);break;default:ov(e,t)}}function cv(e,t){if(e.subtreeFlags&67108864)for(e=e.child;e!==null;){e:{var n=e,r=t;switch(n.tag){case 4:sv(n,r);break e;case 22:n.memoizedState===null&&cv(n,r);break e;default:cv(n,r)}}e=e.sibling}}function lv(e){var t=e.alternate;t!==null&&(e.alternate=null,lv(t)),e.child=null,e.deletions=null,e.sibling=null,e.tag===5&&(t=e.stateNode)!==null&&Sn(t),e.stateNode=null,e.return=null,e.dependencies=null,e.memoizedProps=null,e.memoizedState=null,e.pendingProps=null,e.stateNode=null,e.updateQueue=null}var uv=null,dv=!1;function fv(e,t,n){for(n=n.child;n!==null;)pv(e,t,n),n=n.sibling}function pv(e,t,n){if(mt&&typeof mt.onCommitFiberUnmount==`function`)try{mt.onCommitFiberUnmount(pt,n)}catch{}switch(n.tag){case 26:x0||h1(n,t),fv(e,t,n),n.memoizedState?n.memoizedState.count--:n.stateNode&&!x0&&(n=n.stateNode).parentNode.removeChild(n);break;case 27:x0||h1(n,t),v1(n);var r=uv,i=dv;hb(n.type)&&(uv=n.stateNode,dv=!1),fv(e,t,n),cx(n.stateNode,n.type,n.memoizedProps),uv=r,dv=i;break;case 5:x0||h1(n,t),v1(n);case 6:if(n.tag===6&&v1(n),r=uv,i=dv,uv=null,fv(e,t,n),uv=r,dv=i,uv!==null){if(dv)try{(uv.nodeType===9?uv.body:uv.nodeName===`HTML`?uv.ownerDocument.body:uv).removeChild(n.stateNode),ur=!0}catch(e){c3(n,t,e)}else try{uv.removeChild(n.stateNode),ur=!0}catch(e){c3(n,t,e)}}break;case 18:uv!==null&&(dv?(e=uv,gb(e.nodeType===9?e.body:e.nodeName===`HTML`?e.ownerDocument.body:e,n.stateNode),w7(e)):gb(uv,n.stateNode));break;case 4:r=uv,i=dv,uv=n.stateNode.containerInfo,dv=!0,fv(e,t,n),uv=r,dv=i;break;case 0:case 11:case 14:case 15:d1(2,n,t),x0||d1(4,n,t),fv(e,t,n);break;case 1:x0||(h1(n,t),typeof(r=n.stateNode).componentWillUnmount==`function`&&p1(n,t,r)),fv(e,t,n);break;case 21:fv(e,t,n);break;case 22:x0=(r=x0)||n.memoizedState!==null,fv(e,t,n),x0=r;break;case 30:h1(n,t),fv(e,t,n);break;case 7:x0||h1(n,t),fv(e,t,n);break;default:fv(e,t,n)}}function mv(e,t){if(t.memoizedState===null&&(e=t.alternate)!==null&&(e=e.memoizedState)!==null){e=e.dehydrated;try{w7(e)}catch(e){c3(t,t.return,e)}}}function hv(e,t){if(t.memoizedState===null&&(e=t.alternate)!==null&&(e=e.memoizedState)!==null&&(e=e.dehydrated)!==null)try{w7(e)}catch(e){c3(t,t.return,e)}}function gv(e){switch(e.tag){case 31:case 13:case 19:var t=e.stateNode;return t===null&&(t=e.stateNode=new w0),t;case 22:return e=e.stateNode,(t=e._retryCache)===null&&(t=e._retryCache=new w0),t;default:throw Error(i(435,e.tag))}}function _v(e,t){var n=gv(e);t.forEach(function(t){if(!n.has(t)){n.add(t);var r=p3.bind(null,e,t);t.then(r,r)}})}function vv(e,t,n){var r=t.deletions;if(r!==null)for(var a=0;a<r.length;a++){var o=r[a],s=e,c=t,l=c;e:for(;l!==null;){switch(l.tag){case 27:if(hb(l.type)){uv=l.stateNode,dv=!1;break e}break;case 5:uv=l.stateNode,dv=!1;break e;case 3:case 4:uv=l.stateNode.containerInfo,dv=!0;break e}l=l.return}if(uv===null)throw Error(i(160));pv(s,c,o),uv=null,dv=!1,(s=o.alternate)!==null&&(s.return=null),o.return=null}if(t.subtreeFlags&13886)for(t=t.child;t!==null;)bv(t,e,n),t=t.sibling}var yv=null;function bv(e,t,n){var r=e.alternate,a=e.flags;switch(e.tag){case 0:case 11:case 14:case 15:if(a&4&&(r=e.updateQueue,(r=r===null?null:r.events)!==null))for(var o=0;o<r.length;o++){var s=r[o];s.ref.impl=s.nextImpl}vv(t,e,n),xv(e),a&4&&(d1(3,e,e.return),u1(3,e),d1(5,e,e.return));break;case 1:vv(t,e,n),xv(e),a&512&&(x0||r===null||h1(r,r.return)),a&64&&b0&&(e=e.updateQueue)!==null&&(t=e.callbacks)!==null&&(n=e.shared.hiddenCallbacks,e.shared.hiddenCallbacks=n===null?t:n.concat(t));break;case 26:if(o=yv,vv(t,e,n),xv(e),a&512&&(x0||r===null||h1(r,r.return)),a&4){if(a=r===null?null:r.memoizedState,n=e.memoizedState,r===null){if(n===null){if(e.stateNode===null){if(b0)e.stateNode=ob(e.type,e.memoizedProps,t.containerInfo,e);else{e:{t=e.type,n=e.memoizedProps,a=o.ownerDocument||o;t:switch(t){case`title`:(!(r=a.getElementsByTagName(`title`)[0])||r[bn]||r[pn]||r.namespaceURI===`http://www.w3.org/2000/svg`||r.hasAttribute(`itemprop`))&&(r=a.createElement(t),a.head.insertBefore(r,a.querySelector(`head > title`))),C6(r,t,n),r[pn]=e,er(r),t=r;break e;case`link`:if(o=t5(`link`,`href`,a).get(t+(n.href||``))){for(s=0;s<o.length;s++)if((r=o[s]).getAttribute(`href`)===(n.href==null||n.href===``?null:n.href)&&r.getAttribute(`rel`)===(n.rel==null?null:n.rel)&&r.getAttribute(`title`)===(n.title==null?null:n.title)&&r.getAttribute(`crossorigin`)===(n.crossOrigin==null?null:n.crossOrigin)){o.splice(s,1);break t}}r=a.createElement(t),C6(r,t,n),a.head.appendChild(r);break;case`meta`:if(o=t5(`meta`,`content`,a).get(t+(n.content||``))){for(s=0;s<o.length;s++)if((r=o[s]).getAttribute(`content`)===(n.content==null?null:``+n.content)&&r.getAttribute(`name`)===(n.name==null?null:n.name)&&r.getAttribute(`property`)===(n.property==null?null:n.property)&&r.getAttribute(`http-equiv`)===(n.httpEquiv==null?null:n.httpEquiv)&&r.getAttribute(`charset`)===(n.charSet==null?null:n.charSet)){o.splice(s,1);break t}}r=a.createElement(t),C6(r,t,n),a.head.appendChild(r);break;default:throw Error(i(468,t))}r[pn]=e,er(r),t=r}e.stateNode=t}}else b0||n5(o,e.type,e.stateNode)}else e.stateNode=Cx(o,n,e.memoizedProps)}else a===n?n===null&&e.stateNode!==null&&S1(e,e.memoizedProps,r.memoizedProps):(a===null?(t=r.stateNode)===null||x0||t.parentNode.removeChild(t):a.count--,n===null?b0||n5(o,e.type,e.stateNode):Cx(o,n,e.memoizedProps))}break;case 27:vv(t,e,n),xv(e),a&512&&(x0||r===null||h1(r,r.return)),r!==null&&a&4&&S1(e,e.memoizedProps,r.memoizedProps);break;case 5:if(o=S0,S0=!1,vv(t,e,n),S0=o,xv(e),a&512&&(x0||r===null||h1(r,r.return)),e.flags&32){t=e.stateNode;try{ti(t,``),ur=!0}catch(t){c3(e,e.return,t)}}a&4&&e.stateNode!=null&&(t=e.memoizedProps,S1(e,t,r===null?t:r.memoizedProps)),a&1024&&(C0=!0);break;case 6:if(vv(t,e,n),xv(e),a&4){if(e.stateNode===null)throw Error(i(162));t=e.memoizedProps,n=e.stateNode;try{n.nodeValue=t,ur=!0}catch(t){c3(e,e.return,t)}}break;case 3:if(ur=!1,e5=null,o=yv,yv=fx(t.containerInfo),vv(t,e,n),yv=o,xv(e),a&4&&r!==null&&r.memoizedState.isDehydrated)try{w7(t.containerInfo)}catch(t){c3(e,e.return,t)}C0&&(C0=!1,Sv(e)),ur=!1;break;case 4:a=S0,S0=b0,r=dr(),o=yv,yv=fx(e.stateNode.containerInfo),vv(t,e,n),xv(e),yv=o,ur&&ev&&(tv=!0),ur=r,S0=a;break;case 12:vv(t,e,n),xv(e);break;case 31:vv(t,e,n),xv(e),a&4&&(t=e.updateQueue)!==null&&(e.updateQueue=null,_v(e,t));break;case 13:vv(t,e,n),xv(e),e.child.flags&8192&&e.memoizedState!==null!=(r!==null&&r.memoizedState!==null)&&(l2=it()),a&4&&(t=e.updateQueue)!==null&&(e.updateQueue=null,_v(e,t));break;case 22:o=e.memoizedState!==null,s=r!==null&&r.memoizedState!==null;var c=b0,l=x0,u=S0;b0=c||o,S0=u||o,x0=l||s,vv(t,e,n),x0=l,S0=u,b0=c,xv(e),a&8192&&(t=e.stateNode,t._visibility=o?t._visibility&-2:t._visibility|1,!o||r===null||s||b0||x0||(t=s||x0,n=b0,r=x0,b0=o||b0,x0=t,Ev(e,2),b0=n,x0=r),!o&&S0||ov(e,o)),a&4&&(t=e.updateQueue)!==null&&(n=t.retryQueue)!==null&&(t.retryQueue=null,_v(e,n));break;case 19:vv(t,e,n),xv(e),a&4&&(t=e.updateQueue)!==null&&(e.updateQueue=null,_v(e,t));break;case 30:a&512&&(x0||r===null||h1(r,r.return)),a=dr(),o=ev,s=(n&335544064)===n,c=e.memoizedProps,ev=s&&sc(c.default,c.update)!==`none`,vv(t,e,n),xv(e),s&&r!==null&&ur&&(e.flags|=4),ev=o,ur=a;break;case 21:break;case 7:a&512&&(x0||r===null||h1(r,r.return)),r&&r.stateNode!==null&&(r.stateNode._fragmentFiber=e);default:vv(t,e,n),xv(e)}}function xv(e){var t=e.flags;if(t&2){try{for(var n,r=e.return;r!==null;){if(C1(r)){n=r;break}r=r.return}r=null;for(var a=e.return;a!==null;){if(b1(a)){var o=a.stateNode;r===null?r=[o]:r.push(o)}if(y1(a))break;a=a.return}var s=r;if(n==null)throw Error(i(160));switch(n.tag){case 27:var c=n.stateNode;E1(e,w1(e),c,s);break;case 5:var l=n.stateNode;n.flags&32&&(ti(l,``),n.flags&=-33),E1(e,w1(e),l,s);break;case 3:case 4:var u=n.stateNode.containerInfo;T1(e,w1(e),u,s);break;default:throw Error(i(161))}}catch(t){c3(e,e.return,t)}e.flags&=-3}t&4096&&(e.flags&=-4097)}function Sv(e){if(e.subtreeFlags&1024)for(e=e.child;e!==null;){var t=e;Sv(t),t.tag===5&&t.flags&1024&&(t=t.stateNode,T5=!0,t.reset(),T5=!1),e=e.sibling}}function Cv(e,t){if(t.subtreeFlags&9270)for(t=t.child;t!==null;)wv(t,e),t=t.sibling;else y0(t,!1)}function wv(e,t){var n=e.alternate;if(n===null)d0(e,!1);else switch(e.tag){case 3:if(nv=E0=!1,a0(),Cv(t,e),!E0&&!tv){if((e=i0)!==null)for(var r=0;r<e.length;r+=3){n=e[r];var i=e[r+1];yb(n,e[r+2]),(n=n.ownerDocument.documentElement)!==null&&n.animate({opacity:[0,0],pointerEvents:[`none`,`none`]},{duration:0,fill:`forwards`,pseudoElement:`::view-transition-group(`+i+`)`})}e=t.containerInfo,(e=e.nodeType===9?e.documentElement:e.ownerDocument.documentElement)!==null&&e.style.viewTransitionName===``&&(e.style.viewTransitionName=`none`,e.animate({opacity:[0,0],pointerEvents:[`none`,`none`]},{duration:0,fill:`forwards`,pseudoElement:`::view-transition-group(root)`}),e.animate({width:[0,0],height:[0,0]},{duration:0,fill:`forwards`,pseudoElement:`::view-transition`})),nv=!0}i0=null;break;case 5:Cv(t,e);break;case 4:r=E0,E0=!1,Cv(t,e),E0&&(tv=!0),E0=r;break;case 22:e.memoizedState===null&&(n.memoizedState===null?Cv(t,e):d0(e,!1));break;case 30:r=E0,i=a0(),E0=!1,Cv(t,e),E0&&(e.flags|=4);var a=e.memoizedProps,o=e.stateNode;t=ac(a,o),o=ac(n.memoizedProps,o);var s=sc(a.default,a.update);s===`none`?t=!1:(a=n.memoizedState,n.memoizedState=null,n=e.child,o0=0,t=v0(e,n,t,o,s,a,!0),o0!==(a===null?0:a.length)&&(e.flags|=32)),e.flags&4&&t?(t4(e,e.memoizedProps.onUpdate),i0=i):i!==null&&(i.push.apply(i,i0),i0=i),E0=e.flags&32?!0:r;break;default:Cv(t,e)}}function Tv(e,t){if(t.subtreeFlags&8772)for(t=t.child;t!==null;)av(e,t.alternate,t),t=t.sibling}function Ev(e,t){for(e=e.child;e!==null;){var n=e,r=t;switch(n.tag){case 0:case 11:case 14:case 15:d1(4,n,n.return),Ev(n,r);break;case 1:h1(n,n.return);var i=n.stateNode;typeof i.componentWillUnmount==`function`&&p1(n,n.return,i),Ev(n,r);break;case 27:r&2&&cx(n.stateNode,n.type,n.memoizedProps);case 5:h1(n,n.return),n.tag!==5&&n.tag!==27||v1(n),Ev(n,r);break;case 6:v1(n);break;case 26:h1(n,n.return),i=n.stateNode,n.memoizedState!==null||i===null||x0||i.parentNode.removeChild(i),Ev(n,r);break;case 22:n.memoizedState===null&&Ev(n,r);break;case 30:h1(n,n.return),Ev(n,r);break;case 7:h1(n,n.return);default:Ev(n,r)}e=e.sibling}}function ey(e,t,n){for(n=t.subtreeFlags&8772?n:n&-2,t=t.child;t!==null;){var r=t.alternate,i=e,a=t,o=a.flags,s=!!(n&1);switch(a.tag){case 0:case 11:case 15:ey(i,a,n),u1(4,a);break;case 1:if(ey(i,a,n),r=a,typeof(i=r.stateNode).componentDidMount==`function`)try{i.componentDidMount()}catch(e){c3(r,r.return,e)}if(r=a,(i=r.updateQueue)!==null){var c=r.stateNode;try{var l=i.shared.hiddenCallbacks;if(l!==null)for(i.shared.hiddenCallbacks=null,i=0;i<l.length;i++)uf(l[i],c)}catch(e){c3(r,r.return,e)}}s&&o&64&&f1(a),m1(a,a.return);break;case 27:n&2&&e0(a);case 5:a.tag!==5&&a.tag!==27||_1(a),ey(i,a,n),s&&r===null&&o&4&&x1(a),m1(a,a.return);break;case 6:_1(a);break;case 26:c=a.stateNode,a.memoizedState!==null||c===null||b0||n5(fx(c.ownerDocument),a.type,c),ey(i,a,n),s&&r===null&&o&4&&x1(a),m1(a,a.return);break;case 12:ey(i,a,n);break;case 31:ey(i,a,n),s&&o&4&&mv(i,a);break;case 13:ey(i,a,n),s&&o&4&&hv(i,a);break;case 22:a.memoizedState===null&&ey(i,a,n),m1(a,a.return);break;case 30:ey(i,a,n),m1(a,a.return);break;case 7:m1(a,a.return);default:ey(i,a,n)}t=t.sibling}}function ty(e,t){var n=null;e!==null&&e.memoizedState!==null&&e.memoizedState.cachePool!==null&&(n=e.memoizedState.cachePool.pool),e=null,t.memoizedState!==null&&t.memoizedState.cachePool!==null&&(e=t.memoizedState.cachePool.pool),e!==n&&(e!=null&&e.refCount++,n!=null&&bu(n))}function ny(e,t){e=null,t.alternate!==null&&(e=t.alternate.memoizedState.cache),(t=t.memoizedState.cache)!==e&&(t.refCount++,e!=null&&bu(e))}function ry(e,t,n,r){var i=(n&335544064)===n;if(t.subtreeFlags&(i?10262:10256))for(t=t.child;t!==null;)iy(e,t,n,r),t=t.sibling;else i&&_0(t)}function iy(e,t,n,r){var i=(n&335544064)===n;i&&t.alternate===null&&t.return!==null&&t.return.alternate!==null&&g0(t);var a=t.flags;switch(t.tag){case 0:case 11:case 15:ry(e,t,n,r),a&2048&&u1(9,t);break;case 1:ry(e,t,n,r);break;case 3:ry(e,t,n,r),i&&nv&&(e=e.containerInfo,(e=e.nodeType===9?e.body:e.nodeName===`HTML`?e.ownerDocument.body:e).style.viewTransitionName===`root`&&(e.style.viewTransitionName=``),(e=e.ownerDocument.documentElement)!==null&&e.style.viewTransitionName===`none`&&(e.style.viewTransitionName=``)),a&2048&&(a=null,t.alternate!==null&&(a=t.alternate.memoizedState.cache),(t=t.memoizedState.cache)!==a&&(t.refCount++,a!=null&&bu(a)));break;case 12:if(a&2048){ry(e,t,n,r),a=t.stateNode;try{var o=t.memoizedProps,s=o.id,c=o.onPostCommit;typeof c==`function`&&c(s,t.alternate===null?`mount`:`update`,a.passiveEffectDuration,-0)}catch(e){c3(t,t.return,e)}}else ry(e,t,n,r);break;case 31:case 13:ry(e,t,n,r);break;case 23:break;case 22:o=t.stateNode,s=t.alternate,t.memoizedState===null?(i&&s!==null&&s.memoizedState!==null&&g0(t),o._visibility&2?ry(e,t,n,r):(o._visibility|=2,ay(e,t,n,r,!!(t.subtreeFlags&10256)||!1))):(i&&s!==null&&s.memoizedState===null&&g0(s),o._visibility&2?ry(e,t,n,r):oy(e,t)),a&2048&&ty(s,t);break;case 24:ry(e,t,n,r),a&2048&&ny(t.alternate,t);break;case 30:i&&(a=t.alternate)!==null&&(l0(a.child,!0),l0(t.child,!0)),ry(e,t,n,r);break;default:ry(e,t,n,r)}}function ay(e,t,n,r,i){for(i&&=!!(t.subtreeFlags&10256)||!1,t=t.child;t!==null;){var a=e,o=t,s=n,c=r,l=o.flags;switch(o.tag){case 0:case 11:case 15:ay(a,o,s,c,i),u1(8,o);break;case 23:break;case 22:var u=o.stateNode;o.memoizedState===null?(u._visibility|=2,ay(a,o,s,c,i)):u._visibility&2?ay(a,o,s,c,i):oy(a,o),i&&l&2048&&ty(o.alternate,o);break;case 24:ay(a,o,s,c,i),i&&l&2048&&ny(o.alternate,o);break;default:ay(a,o,s,c,i)}t=t.sibling}}function oy(e,t){if(t.subtreeFlags&10256)for(t=t.child;t!==null;){var n=e,r=t,i=r.flags;switch(r.tag){case 22:oy(n,r),i&2048&&ty(r.alternate,r);break;case 24:oy(n,r),i&2048&&ny(r.alternate,r);break;default:oy(n,r)}t=t.sibling}}var sy=8192;function cy(e,t,n){if(e.subtreeFlags&sy)for(e=e.child;e!==null;)ly(e,t,n),e=e.sibling}function ly(e,t,n){switch(e.tag){case 26:cy(e,t,n),e.flags&sy&&(e.memoizedState===null?(e=e.stateNode,(t&335544128)===t&&s5(n,e)):c5(n,yv,e.memoizedState,e.memoizedProps));break;case 5:cy(e,t,n),e.flags&sy&&(e=e.stateNode,(t&335544128)===t&&s5(n,e));break;case 3:case 4:var r=yv;yv=fx(e.stateNode.containerInfo),cy(e,t,n),yv=r;break;case 22:e.memoizedState===null&&((r=e.alternate)!==null&&r.memoizedState!==null?(r=sy,sy=16777216,cy(e,t,n),sy=r):cy(e,t,n));break;case 30:if((e.flags&sy)!==0&&(r=e.memoizedProps.name)!=null&&r!==`auto`){var i=e.stateNode;i.paired=null,n0===null&&(n0=new Map),n0.set(r,i)}cy(e,t,n);break;default:cy(e,t,n)}}function uy(e){var t=e.alternate;if(t!==null&&(e=t.child)!==null){t.child=null;do t=e.sibling,e.sibling=null,e=t;while(e!==null)}}function dy(e){var t=e.deletions;if(e.flags&16){if(t!==null)for(var n=0;n<t.length;n++){var r=t[n];T0=r,my(r,e)}uy(e)}if(e.subtreeFlags&10256)for(e=e.child;e!==null;)fy(e),e=e.sibling}function fy(e){switch(e.tag){case 0:case 11:case 15:dy(e),e.flags&2048&&d1(9,e,e.return);break;case 3:case 12:dy(e);break;case 22:var t=e.stateNode;e.memoizedState!==null&&t._visibility&2&&(e.return===null||e.return.tag!==13)?(t._visibility&=-3,py(e)):dy(e);break;default:dy(e)}}function py(e){var t=e.deletions;if(e.flags&16){if(t!==null)for(var n=0;n<t.length;n++){var r=t[n];T0=r,my(r,e)}uy(e)}for(e=e.child;e!==null;){switch((t=e).tag){case 0:case 11:case 15:d1(8,t,t.return),py(t);break;case 22:(n=t.stateNode)._visibility&2&&(n._visibility&=-3,py(t));break;default:py(t)}e=e.sibling}}function my(e,t){for(;T0!==null;){var n=T0;switch(n.tag){case 0:case 11:case 15:d1(8,n,t);break;case 23:case 22:if(n.memoizedState!==null&&n.memoizedState.cachePool!==null){var r=n.memoizedState.cachePool.pool;r!=null&&r.refCount++}break;case 24:bu(n.memoizedState.cache)}if((r=n.child)!==null)r.return=n,T0=r;else for(n=e;T0!==null;){r=T0;var i=r.sibling,a=r.return;if(lv(r),r===n){T0=null;break}if(i!==null){i.return=a,T0=i;break}T0=a}}}var hy={getCacheForType:function(e){var t=fu(vu),n=t.data.get(e);return n===void 0&&(n=e(),t.data.set(e,n)),n},cacheSignal:function(){return fu(vu).controller.signal}},gy=typeof WeakMap==`function`?WeakMap:Map,_y=0,vy=null,yy=null,by=0,xy=0,Sy=null,Cy=!1,wy=!1,Ty=!1,Ey=0,e2=0,t2=0,n2=0,r2=0,i2=0,a2=0,o2=null,s2=null,c2=!1,l2=0,u2=0,d2=1/0,f2=null,p2=null,m2=0,h2=null,g2=null,_2=0,v2=0,y2=null,b2=null,x2=null,S2=null,C2=null,w2=0,T2=null;function E2(){return _y&2&&by!==0?by&-by:V.T===null?un():e6()}function e4(){if(i2===0){if(!(by&536870912)||X){var e=bt;!((bt<<=1)&3932160)&&(bt=262144),i2=e}else i2=536870912}return(e=_f.current)!==null&&(e.flags|=32),i2}function t4(e,t){if(t!=null){var n=e.stateNode,r=n.ref;r===null&&(r=n.ref=e8(ac(e.memoizedProps,n))),S2===null&&(S2=[]),S2.push(t.bind(null,r))}}function n4(e,t,n){(e===vy&&(xy===2||xy===9)||e.cancelPendingCommit!==null)&&(l4(e,0),o4(e,by,i2,!1)),nn(e,n),_y&2&&e===vy||(e===vy&&(!(_y&2)&&(n2|=n),e2===4&&o4(e,by,i2,!1)),b3(e))}function r4(e,t,n){if(_y&6)throw Error(i(327));var r=!n&&!(t&127)&&(t&e.expiredLanes)===0||wt(e,t),a=r?_4(e,t):h4(e,t,!0),o=r;do{if(a===0){wy&&!r&&o4(e,t,0,!1);break}if(n=e.current.alternate,o&&!a4(n))a=h4(e,t,!1),o=!1;else{if(a===2){if(o=t,e.errorRecoveryDisabledLanes&o)var s=0;else s=e.pendingLanes&-536870913,s=s===0?s&536870912?536870912:0:s;if(s!==0){t=s;e:{var c=e;a=o2;var l=c.current.memoizedState.isDehydrated;if(l&&(l4(c,s).flags|=256),(s=h4(c,s,!1))!==2&&s!==6){if(Ty&&!l){c.errorRecoveryDisabledLanes|=o,n2|=o,a=4;break e}o=s2,s2=a,o!==null&&(s2===null?s2=o:s2.push.apply(s2,o))}a=s}if(o=!1,a!==2)continue}}if(a===1){l4(e,0),o4(e,t,0,!0);break}e:{switch(r=e,o=a){case 0:case 1:throw Error(i(345));case 4:if((t&4194048)!==t&&(t&62914560)!==t)break;case 6:o4(r,t,i2,!Cy);break e;case 2:s2=null;break;case 3:case 5:break;default:throw Error(i(329))}if((t&62914560)===t&&(a=l2+300-it(),10<a)){if(o4(r,t,i2,!Cy),Ct(r,0,!0)!==0)break e;_2=t,r.timeoutHandle=lb(i4.bind(null,r,n,s2,f2,c2,t,i2,n2,a2,Cy,o,`Throttled`,-0,0),a);break e}i4(r,n,s2,f2,c2,t,i2,n2,a2,Cy,o,null,-0,0)}break}}while(1);b3(e)}function i4(e,t,n,r,i,a,o,s,c,l,u,d,f,p){e.timeoutHandle=-1;var m=t.subtreeFlags,h=(a&335544064)===a;d=null,(h||m&8192||(m&16785408)==16785408)&&(d={stylesheets:null,count:0,imgCount:0,imgBytes:0,suspenseyImages:[],waitingForImages:!0,waitingForViewTransition:!1,unsuspend:li},n0=null,ly(t,a,d),h&&(m=d,h=e.containerInfo,(h=(h.nodeType===9?h:h.ownerDocument).__reactViewTransition)!=null&&(m.count++,m.waitingForViewTransition=!0,m=f5.bind(m),h.finished.then(m,m))),m=(a&62914560)===a?l2-it():(a&4194048)===a?u2-it():0,(m=u5(d,m))!==null)?(_2=a,e.cancelPendingCommit=m(w4.bind(null,e,t,a,n,r,i,o,s,c,l,u,d,null,f,p)),o4(e,a,o,!l)):w4(e,t,a,n,r,i,o,s,c,l,u,d)}function a4(e){for(var t=e;;){var n=t.tag;if((n===0||n===11||n===15)&&t.flags&16384&&(n=t.updateQueue)!==null&&(n=n.stores)!==null)for(var r=0;r<n.length;r++){var i=n[r],a=i.getSnapshot;i=i.value;try{if(!ns(a(),i))return!1}catch{return!1}}if(n=t.child,t.subtreeFlags&16384&&n!==null)n.return=t,t=n;else{if(t===e)break;for(;t.sibling===null;){if(t.return===null||t.return===e)return!0;t=t.return}t.sibling.return=t.return,t=t.sibling}}return!0}function o4(e,t,n,r){t=Tt(e,t),t&=~r2,t&=~n2,e.suspendedLanes|=t,e.pingedLanes&=~t,r&&(e.warmLanes|=t),r=e.expirationTimes;for(var i=t;0<i;){var a=31-gt(i),o=1<<a;r[a]=-1,i&=~o}n!==0&&an(e,n,t)}function s4(){return _y&6?!0:(x3(0,!1),!1)}function c4(){if(yy!==null){if(xy===0)var e=yy.return;else e=yy,iu=ru=null,yp(e),vd=null,yd=0,e=yy;for(;e!==null;)l1(e.alternate,e),e=e.return;yy=null}}function l4(e,t){var n=e.timeoutHandle;return n!==-1&&(e.timeoutHandle=-1,ub(n)),(n=e.cancelPendingCommit)!==null&&(e.cancelPendingCommit=null,n()),_2=0,c4(),vy=e,yy=n=Sc(e.current,null),by=t,xy=0,Sy=null,Cy=!1,wy=wt(e,t),Ty=!1,a2=i2=r2=n2=t2=e2=0,s2=o2=null,c2=!1,Ey=Tt(e,t),fc(),n}function u4(e,t){Q=null,V.H=ng,t===cd||t===ud?(t=gd(),xy=3):t===ld?(t=gd(),xy=4):xy=t===bg?8:typeof t==`object`&&t&&typeof t.then==`function`?6:1,Sy=t,yy===null&&(e2=1,mg(e,rl(t,e.current)))}function d4(){var e=_f.current;return e===null?!0:(by&4194048)===by?vf===null:(by&62914560)===by||by&536870912?e===vf:!1}function f4(){var e=V.H;return V.H=ng,e===null?ng:e}function p4(){var e=V.A;return V.A=hy,e}function m4(){e2=4,Cy||(by&4194048)!==by&&_f.current!==null||(wy=!0),!(t2&0x7ffffff)&&!(n2&0x7ffffff)||vy===null||o4(vy,by,i2,!1)}function h4(e,t,n){var r=_y;_y|=2;var i=f4(),a=p4();(vy!==e||by!==t)&&(f2=null,l4(e,t)),t=!1;var o=e2;e:do try{if(xy!==0&&yy!==null){var s=yy,c=Sy;switch(xy){case 8:c4(),o=6;break e;case 3:case 2:case 9:case 6:_f.current===null&&(t=!0);var l=xy;if(xy=0,Sy=null,x4(e,s,c,l),n&&wy){o=0;break e}break;default:l=xy,xy=0,Sy=null,x4(e,s,c,l)}}g4(),o=e2;break}catch(t){u4(e,t)}while(1);return t&&e.shellSuspendCounter++,iu=ru=null,_y=r,V.H=i,V.A=a,yy===null&&(vy=null,by=0,fc()),o}function g4(){for(;yy!==null;)y4(yy)}function _4(e,t){var n=_y;_y|=2;var r=f4(),a=p4();vy!==e||by!==t?(f2=null,d2=it()+500,l4(e,t)):wy=wt(e,t);e:do try{if(xy!==0&&yy!==null){t=yy;var o=Sy;t:switch(xy){case 1:xy=0,Sy=null,x4(e,t,o,1);break;case 2:case 9:if(fd(o)){xy=0,Sy=null,b4(t);break}t=function(){xy!==2&&xy!==9||vy!==e||(xy=7),b3(e)},o.then(t,t);break e;case 3:xy=7;break e;case 4:xy=5;break e;case 7:fd(o)?(xy=0,Sy=null,b4(t)):(xy=0,Sy=null,x4(e,t,o,7));break;case 5:var s=null;switch(yy.tag){case 26:s=yy.memoizedState;case 5:case 27:var c=yy;if(s?a5(s):c.stateNode.complete){xy=0,Sy=null;var l=c.sibling;if(l!==null)yy=l;else{var u=c.return;u===null?yy=null:(yy=u,S4(u))}break t}}xy=0,Sy=null,x4(e,t,o,5);break;case 6:xy=0,Sy=null,x4(e,t,o,6);break;case 8:c4(),e2=6;break e;default:throw Error(i(462))}}v4();break}catch(t){u4(e,t)}while(1);return iu=ru=null,V.H=r,V.A=a,_y=n,yy===null?(vy=null,by=0,fc(),e2):0}function v4(){for(;yy!==null&&!nt();)y4(yy)}function y4(e){var t=e1(e.alternate,e,Ey);e.memoizedProps=e.pendingProps,t===null?S4(e):yy=t}function b4(e){var t=e,n=t.alternate;switch(t.tag){case 15:case 0:t=s_(n,t,t.pendingProps,t.type,void 0,by);break;case 11:t=s_(n,t,t.pendingProps,t.type.render,t.ref,by);break;case 5:yp(t);var r=t;r===vl&&(X?(Tl(r),r.tag===5&&r.stateNode!=null&&(yl=r.stateNode)):(Tl(r),X=!0));default:l1(n,t),t=yy=Cc(t,Ey),t=e1(n,t,Ey)}e.memoizedProps=e.pendingProps,t===null?S4(e):yy=t}function x4(e,t,n,r){iu=ru=null,yp(t),vd=null,yd=0;var i=t.return;try{if(yg(e,i,t,n,by)){e2=1,mg(e,rl(n,e.current)),yy=null;return}}catch(t){if(i!==null)throw yy=i,t;e2=1,mg(e,rl(n,e.current)),yy=null;return}t.flags&32768?(X||r===1?e=!0:wy||by&536870912?e=!1:(Cy=e=!0,(r===2||r===9||r===3||r===6)&&(r=_f.current)!==null&&r.tag===13&&(r.flags|=16384)),C4(t,e)):S4(t)}function S4(e){var t=e;do{if(t.flags&32768){C4(t,Cy);return}e=t.return;var n=s1(t.alternate,t,Ey);if(n!==null){yy=n;return}if((t=t.sibling)!==null){yy=t;return}yy=t=e}while(t!==null);e2===0&&(e2=5)}function C4(e,t){do{var n=c1(e.alternate,e);if(n!==null){n.flags&=32767,yy=n;return}if((n=e.return)!==null&&(n.flags|=32768,n.subtreeFlags=0,n.deletions=null),!t&&(e=e.sibling)!==null){yy=e;return}yy=e=n}while(e!==null);e2=6,yy=null}function w4(e,t,n,r,a,o,s,c,l,u,d,f){e.cancelPendingCommit=null;do a3();while(m2!==0);if(_y&6)throw Error(i(327));if(t!==null){if(t===e.current)throw Error(i(177));e===vy&&(yy=vy=null,by=0),g2=t,h2=e,_2=n,y2=a,b2=r,T4(e,t,n,s,c,l,f)}}function T4(e,t,n,r,i,a,o){var s=t.lanes|t.childLanes;if(v2=s,s|=dc,rn(e,n,s,r,i,a),S2=null,(n&335544064)===n?(C2=function(e){var t=e.transitionTypes;return e.transitionTypes=null,t}(e),r=10262):(C2=null,r=10256),(t.subtreeFlags&r)!==0||(t.flags&r)!==0?(e.callbackNode=null,e.callbackPriority=0,function(e,t){return et(e,t)}(ct,function(){return o3(),null})):(e.callbackNode=null,e.callbackPriority=0),t0=!1,r=!!(t.flags&13878),t.subtreeFlags&13878||r){r=V.T,V.T=null,i=H.p,H.p=2,a=_y,_y|=4;try{rv(e,t,n)}finally{_y=a,H.p=i,V.T=r}}m2=1,t0?x2=Tb(o,e.containerInfo,C2,t3,n3,e3,r3,o3,E4,null,null):(t3(),n3(),r3())}function E4(e){m2!==0&&(0,h2.onRecoverableError)(e,{componentStack:null})}function e3(){m2===3&&(m2=0,wv(g2,h2),m2=4)}function t3(){if(m2===1){m2=0;var e=h2,t=g2,n=_2,r=!!(t.flags&13878);if(t.subtreeFlags&13878||r){r=V.T,V.T=null;var i=H.p;H.p=2;var a=_y;_y|=4;try{ev=tv=!1,bv(t,e,n),n=nb;var o=cs(e.containerInfo),s=n.focusedElem,c=n.selectionRange;if(o!==s&&s&&s.ownerDocument&&ss(s.ownerDocument.documentElement,s)){if(c!==null&&ls(s)){var l=c.start,u=c.end;if(u===void 0&&(u=l),`selectionStart`in s)s.selectionStart=l,s.selectionEnd=Math.min(u,s.value.length);else{var d=s.ownerDocument||document,f=d&&d.defaultView||window;if(f.getSelection){var p=f.getSelection(),m=s.textContent.length,h=Math.min(c.start,m),g=c.end===void 0?h:Math.min(c.end,m);!p.extend&&h>g&&(o=g,g=h,h=o);var _=os(s,h),v=os(s,g);if(_&&v&&(p.rangeCount!==1||p.anchorNode!==_.node||p.anchorOffset!==_.offset||p.focusNode!==v.node||p.focusOffset!==v.offset)){var y=d.createRange();y.setStart(_.node,_.offset),p.removeAllRanges(),h>g?(p.addRange(y),p.extend(v.node,v.offset)):(y.setEnd(v.node,v.offset),p.addRange(y))}}}}for(d=[],p=s;p=p.parentNode;)p.nodeType===1&&d.push({element:p,left:p.scrollLeft,top:p.scrollTop});for(typeof s.focus==`function`&&s.focus(),s=0;s<d.length;s++){var b=d[s];b.element.scrollLeft=b.left,b.element.scrollTop=b.top}}T5=!!tb,nb=tb=null}finally{_y=a,H.p=i,V.T=r}}e.current=t,m2=2}}function n3(){if(m2===2){m2=0;var e=h2,t=g2,n=!!(t.flags&8772);if(t.subtreeFlags&8772||n){n=V.T,V.T=null;var r=H.p;H.p=2;var i=_y;_y|=4;try{av(e,t.alternate,t)}finally{_y=i,H.p=r,V.T=n}}m2=3}}function r3(){if(m2===4||m2===3){m2=0;var e=x2;x2=null,rt();var t=h2,n=g2,r=_2,i=b2,a=(r&335544064)===r?10262:10256;if((n.subtreeFlags&a)!==0||(n.flags&a)!==0?m2=5:(m2=0,g2=h2=null,i3(t,t.pendingLanes)),(a=t.pendingLanes)===0&&(p2=null),ln(r),n=n.stateNode,mt&&typeof mt.onCommitFiberRoot==`function`)try{mt.onCommitFiberRoot(pt,n,void 0,(n.current.flags&128)==128)}catch{}if(i!==null){n=V.T,a=H.p,H.p=2,V.T=null;try{for(var o=t.onRecoverableError,s=0;s<i.length;s++){var c=i[s];o(c.value,{componentStack:c.stack})}}finally{V.T=n,H.p=a}}if(i=S2,o=C2,C2=null,i!==null&&(S2=null,o===null&&(o=[]),e!==null))for(c=0;c<i.length;c++)(n=(0,i[c])(o))!==void 0&&e.finished.finally(n);_2&3&&a3(),b3(t),a=t.pendingLanes,r&261930&&a&42?t===T2?w2++:(w2=0,T2=t):(w2=0,T2=null),x3(0,!1)}}function i3(e,t){(e.pooledCacheLanes&=t)===0&&(t=e.pooledCache)!=null&&(e.pooledCache=null,bu(t))}function a3(){return x2!==null&&(x2.skipTransition(),x2=null),t3(),n3(),r3(),o3()}function o3(){if(m2!==5)return!1;var e=h2,t=v2;v2=0;var n=ln(_2),r=V.T,a=H.p;try{H.p=32>n?32:n,V.T=null,n=y2,y2=null;var o=h2,s=_2;if(m2=0,g2=h2=null,_2=0,_y&6)throw Error(i(331));var c=_y;if(_y|=4,fy(o.current),iy(o,o.current,s,n),_y=c,x3(0,!1),mt&&typeof mt.onPostCommitFiberRoot==`function`)try{mt.onPostCommitFiberRoot(pt,o)}catch{}return!0}finally{H.p=a,V.T=r,i3(e,t)}}function s3(e,t,n){t=rl(n,t),t=gg(e.stateNode,t,2),(e=rf(e,t,2))!==null&&(nn(e,2),b3(e))}function c3(e,t,n){if(e.tag===3)s3(e,e,n);else for(;t!==null;){if(t.tag===3){s3(t,e,n);break}if(t.tag===1){var r=t.stateNode;if(typeof t.type.getDerivedStateFromError==`function`||typeof r.componentDidCatch==`function`&&(p2===null||!p2.has(r))){e=rl(n,e),n=_g(2),(r=rf(t,n,2))!==null&&(vg(n,r,t,e),nn(r,2),b3(r));break}}t=t.return}}function l3(e,t,n){var r=e.pingCache;if(r===null){r=e.pingCache=new gy;var i=new Set;r.set(t,i)}else(i=r.get(t))===void 0&&(i=new Set,r.set(t,i));i.has(n)||(Ty=!0,i.add(n),e=u3.bind(null,e,t,n),t.then(e,e))}function u3(e,t,n){var r=e.pingCache;r!==null&&r.delete(t),e.pingedLanes|=e.suspendedLanes&n,e.warmLanes&=~n,vy===e&&(by&n)===n&&(e2===4||e2===3&&(by&62914560)===by&&300>it()-l2?_y&2?r2|=n:l4(e,0):r2|=n,a2===by&&(a2=0)),b3(e)}function d3(e,t){t===0&&(t=en()),(e=hc(e,t))!==null&&(nn(e,t),b3(e))}function f3(e){var t=e.memoizedState,n=0;t!==null&&(n=t.retryLane),d3(e,n)}function p3(e,t){var n=0;switch(e.tag){case 31:case 13:var r=e.stateNode,a=e.memoizedState;a!==null&&(n=a.retryLane);break;case 19:r=e.stateNode;break;case 22:r=e.stateNode._retryCache;break;default:throw Error(i(314))}r!==null&&r.delete(t),d3(e,n)}var m3=null,h3=null,g3=!1,_3=!1,v3=!1,y3=0;function b3(e){e!==h3&&e.next===null&&(h3===null?m3=h3=e:h3=h3.next=e),_3=!0,g3||(g3=!0,pb(function(){_y&6?et(ot,S3):C3()}))}function x3(e,t){if(!v3&&_3){v3=!0;do for(var n=!1,r=m3;r!==null;){if(!t){if(e!==0){var i=r.pendingLanes;if(i===0)var a=0;else{var o=r.suspendedLanes,s=r.pingedLanes;a=(1<<31-gt(42|e)+1)-1,a&=i&~(o&~s),a=a&0xc000095?a&0xc000095|1:a?a|2:0}a!==0&&(n=!0,E3(r,a))}else a=by,!((a=Ct(r,r===vy?a:0,r.cancelPendingCommit!==null||r.timeoutHandle!==-1))&3)||wt(r,a)||(n=!0,E3(r,a))}r=r.next}while(n);v3=!1}}function S3(){C3()}function C3(){_3=g3=!1;var e=0;y3!==0&&function(){var e=window.event;return e&&e.type===`popstate`?e!==cb&&(cb=e,!0):(cb=null,!1)}()&&(e=y3);for(var t=it(),n=null,r=m3;r!==null;){var i=r.next,a=w3(r,t);a===0?(r.next=null,n===null?m3=i:n.next=i,i===null&&(h3=n)):(n=r,(e!==0||a&3)&&(_3=!0)),r=i}m2!==0&&m2!==5||x3(e,!1),y3!==0&&(y3=0)}function w3(e,t){for(var n=e.suspendedLanes,r=e.pingedLanes,i=e.expirationTimes,a=e.pendingLanes&-62914561;0<a;){var o=31-gt(a),s=1<<o,c=i[o];c===-1?((s&n)===0||(s&r)!==0)&&(i[o]=Et(s,t)):c<=t&&(e.expiredLanes|=s),a&=~s}if(t=vy,n=by,n=Ct(e,e===t?n:0,e.cancelPendingCommit!==null||e.timeoutHandle!==-1),r=e.callbackNode,n===0||e===t&&(xy===2||xy===9)||e.cancelPendingCommit!==null)return r!==null&&r!==null&&tt(r),e.callbackNode=null,e.callbackPriority=0;if(!(n&3)||wt(e,n)){if((t=n&-n)===e.callbackPriority)return t;switch(r!==null&&tt(r),ln(n)){case 2:case 8:n=st;break;case 32:n=ct;break;case 268435456:n=ut;break;default:n=ct}return r=T3.bind(null,e),n=et(n,r),e.callbackPriority=t,e.callbackNode=n,t}return r!==null&&r!==null&&tt(r),e.callbackPriority=2,e.callbackNode=null,2}function T3(e,t){if(m2!==0&&m2!==5)return e.callbackNode=null,e.callbackPriority=0,null;var n=e.callbackNode;if(a3()&&e.callbackNode!==n)return null;var r=by;return(r=Ct(e,e===vy?r:0,e.cancelPendingCommit!==null||e.timeoutHandle!==-1))===0?null:(r4(e,r,t),w3(e,it()),e.callbackNode!=null&&e.callbackNode===n?T3.bind(null,e):null)}function E3(e,t){if(a3())return null;r4(e,t,!0)}function e6(){if(y3===0){var e=Tu;e===0&&(e=yt,!((yt<<=1)&261888)&&(yt=256)),y3=e}return y3}function t6(e){return e==null||typeof e==`symbol`||typeof e==`boolean`?null:typeof e==`function`?e:ci(e)}function n6(e,t,n,r,i){if(t===`submit`&&n&&n.stateNode===i){var a=t6((i[mn]||null).action),o=r.submitter;o&&(t=(t=o[mn]||null)?t6(t.formAction):o.getAttribute(`formAction`))!==null&&(a=t,o=null);var s=new na(`action`,`action`,null,r,i);e.push({event:s,listeners:[{instance:null,listener:function(){if(r.defaultPrevented){if(y3!==0){var e=new FormData(i,o);hh(n,{pending:!0,data:e,method:i.method,action:a},null,e)}}else typeof a==`function`&&(s.preventDefault(),e=new FormData(i,o),hh(n,{pending:!0,data:e,method:i.method,action:a},a,e))},currentTarget:i}]})}}for(var r6=0;r6<nc.length;r6++){var i6=nc[r6];rc(i6.toLowerCase(),`on`+(i6[0].toUpperCase()+i6.slice(1)))}rc(xs,`onAnimationEnd`),rc(Ss,`onAnimationIteration`),rc(Cs,`onAnimationStart`),rc(`dblclick`,`onDoubleClick`),rc(`focusin`,`onFocus`),rc(`focusout`,`onBlur`),rc(ws,`onTransitionRun`),rc(Ts,`onTransitionStart`),rc(Es,`onTransitionCancel`),rc(ec,`onTransitionEnd`),ar(`onMouseEnter`,[`mouseout`,`mouseover`]),ar(`onMouseLeave`,[`mouseout`,`mouseover`]),ar(`onPointerEnter`,[`pointerout`,`pointerover`]),ar(`onPointerLeave`,[`pointerout`,`pointerover`]),ir(`onChange`,`change click focusin focusout input keydown keyup selectionchange`.split(` `)),ir(`onSelect`,`focusout contextmenu dragend focusin keydown keyup mousedown mouseup selectionchange`.split(` `)),ir(`onBeforeInput`,[`compositionend`,`keypress`,`textInput`,`paste`]),ir(`onCompositionEnd`,`compositionend focusout keydown keypress keyup mousedown`.split(` `)),ir(`onCompositionStart`,`compositionstart focusout keydown keypress keyup mousedown`.split(` `)),ir(`onCompositionUpdate`,`compositionupdate focusout keydown keypress keyup mousedown`.split(` `));var a6=`abort canplay canplaythrough durationchange emptied encrypted ended error loadeddata loadedmetadata loadstart pause play playing progress ratechange resize seeked seeking stalled suspend timeupdate volumechange waiting`.split(` `),o6=new Set(`beforetoggle cancel close invalid load scroll scrollend toggle`.split(` `).concat(a6));function s6(e,t){t=!!(t&4);for(var n=0;n<e.length;n++){var r=e[n],i=r.event;r=r.listeners;e:{var a=void 0;if(t)for(var o=r.length-1;0<=o;o--){var s=r[o],c=s.instance,l=s.currentTarget;if(s=s.listener,c!==a&&i.isPropagationStopped())break e;a=s,i.currentTarget=l;try{a(i)}catch(e){cc(e)}i.currentTarget=null,a=c}else for(o=0;o<r.length;o++){if(s=r[o],c=s.instance,l=s.currentTarget,s=s.listener,c!==a&&i.isPropagationStopped())break e;a=s,i.currentTarget=l;try{a(i)}catch(e){cc(e)}i.currentTarget=null,a=c}}}}function $(e,t){var n=t[gn];n===void 0&&(n=t[gn]=new Set);var r=e+`__bubble`;n.has(r)||(d6(t,e,2,!1),n.add(r))}function c6(e,t,n){var r=0;t&&(r|=4),d6(n,e,r,t)}var l6=`_reactListening`+Math.random().toString(36).slice(2);function u6(e){if(!e[l6]){e[l6]=!0,nr.forEach(function(t){t!==`selectionchange`&&(o6.has(t)||c6(t,!1,e),c6(t,!0,e))});var t=e.nodeType===9?e:e.ownerDocument;t===null||t[l6]||(t[l6]=!0,c6(`selectionchange`,!1,t))}}function d6(e,t,n,r){switch(a7(t)){case 2:var i=E5;break;case 8:i=e7;break;default:i=t7}n=i.bind(null,t,n,e),i=void 0,!vi||t!==`touchstart`&&t!==`touchmove`&&t!==`wheel`||(i=!0),r?i===void 0?e.addEventListener(t,n,!0):e.addEventListener(t,n,{capture:!0,passive:i}):i===void 0?e.addEventListener(t,n,!1):e.addEventListener(t,n,{passive:i})}function f6(e,t,n,r,i){var o=r;if(!(t&1)&&!(t&2)&&r!==null)e:for(;;){if(r===null)return;var s=r.tag;if(s===3||s===4){var c=r.stateNode.containerInfo;if(c===i)break;if(s===4)for(s=r.return;s!==null;){var l=s.tag;if((l===3||l===4)&&s.stateNode.containerInfo===i)return;s=s.return}for(;c!==null;){if((s=Cn(c))===null)return;if((l=s.tag)===5||l===6||l===26||l===27){r=o=s;continue e}c=c.parentNode}}r=r.return}hi(function(){var r=o,i=di(n),s=[];e:{var c=tc.get(e);if(c!==void 0){var l=na,u=e;switch(e){case`keypress`:if(wi(n)===0)break e;case`keydown`:case`keyup`:l=ba;break;case`focusin`:u=`focus`,l=da;break;case`focusout`:u=`blur`,l=da;break;case`beforeblur`:case`afterblur`:l=da;break;case`click`:if(n.button===2)break e;case`auxclick`:case`dblclick`:case`mousedown`:case`mousemove`:case`mouseup`:case`mouseout`:case`mouseover`:case`contextmenu`:l=la;break;case`drag`:case`dragend`:case`dragenter`:case`dragexit`:case`dragleave`:case`dragover`:case`dragstart`:case`drop`:l=ua;break;case`touchcancel`:case`touchend`:case`touchmove`:case`touchstart`:l=Ca;break;case xs:case Ss:case Cs:l=fa;break;case ec:l=wa;break;case`scroll`:case`scrollend`:l=ia;break;case`wheel`:l=Ta;break;case`copy`:case`cut`:case`paste`:l=pa;break;case`gotpointercapture`:case`lostpointercapture`:case`pointercancel`:case`pointerdown`:case`pointermove`:case`pointerout`:case`pointerover`:case`pointerup`:l=xa;break;case`submit`:l=Sa;break;case`toggle`:case`beforetoggle`:l=Ea}var d=!!(t&4),f=!d&&(e===`scroll`||e===`scrollend`),p=d?c===null?null:c+`Capture`:c;d=[];for(var m=r,h;m!==null;){var g=m;if(h=g.stateNode,(g=g.tag)!==5&&g!==26&&g!==27||h===null||p===null||(g=gi(m,p))!=null&&d.push(p6(m,g,h)),f)break;m=m.return}0<d.length&&(c=new l(c,u,null,n,i),s.push({event:c,listeners:d}))}}if(!(t&7)){e:{if(l=e===`mouseover`||e===`pointerover`,c=e===`mouseout`||e===`pointerout`,l&&n!==ui&&(u=n.relatedTarget||n.fromElement)&&(Cn(u)||u[hn]))break e;(c||l)&&(u=i.window===i?i:(l=i.ownerDocument)?l.defaultView||l.parentWindow:window,c?(l=n.relatedTarget||n.toElement,c=r,(l=l?Cn(l):null)!==null&&(f=a(l),d=l.tag,l!==f||d!==5&&d!==27&&d!==6)&&(l=null)):(c=null,l=r),c!==l&&(d=la,g=`onMouseLeave`,p=`onMouseEnter`,m=`mouse`,(e===`pointerout`||e===`pointerover`)&&(d=xa,g=`onPointerLeave`,p=`onPointerEnter`,m=`pointer`),f=c==null?u:Tn(c),h=l==null?u:Tn(l),u=new d(g,m+`leave`,c,n,i),u.target=f,u.relatedTarget=h,g=null,Cn(i)===r&&(d=new d(p,m+`enter`,l,n,i),d.target=h,d.relatedTarget=f,g=d),f=g,d=c&&l?T(c,l,h6):null,c!==null&&g6(s,u,c,d,!1),l!==null&&f!==null&&g6(s,f,l,d,!0)))}e:{if(c=r?Tn(r):window,(l=c.nodeName&&c.nodeName.toLowerCase())===`select`||l===`input`&&c.type===`file`)var _=yo;else if(mo(c)){if(bo)_=ts;else{_=Eo;var v=To}}else!(l=c.nodeName)||l.toLowerCase()!==`input`||c.type!==`checkbox`&&c.type!==`radio`?r&&ai(r.elementType)&&(_=yo):_=es;if(_&&=_(e,r)){ho(s,_,n,i);break e}v&&v(e,c,r)}switch(v=r?Tn(r):window,e){case`focusin`:(mo(v)||v.contentEditable===`true`)&&(ds=v,fs=r,ps=null);break;case`focusout`:ps=fs=ds=null;break;case`mousedown`:ms=!0;break;case`contextmenu`:case`mouseup`:case`dragend`:ms=!1,hs(s,n,i);break;case`selectionchange`:if(us)break;case`keydown`:case`keyup`:hs(s,n,i)}var y;if(to)e:{switch(e){case`compositionstart`:var b=`onCompositionStart`;break e;case`compositionend`:b=`onCompositionEnd`;break e;case`compositionupdate`:b=`onCompositionUpdate`;break e}b=void 0}else lo?so(e,n)&&(b=`onCompositionEnd`):e===`keydown`&&n.keyCode===229&&(b=`onCompositionStart`);b&&(io&&n.locale!==`ko`&&(lo||b!==`onCompositionStart`?b===`onCompositionEnd`&&lo&&(y=Ci()):(bi=i,xi=`value`in bi?bi.value:bi.textContent,lo=!0)),v=m6(r,b),0<v.length&&(b=new ma(b,e,null,n,i),s.push({event:b,listeners:v}),(y||(y=co(n))!==null)&&(b.data=y))),(y=ro?uo(e,n):fo(e,n))&&(b=m6(r,`onBeforeInput`),0<b.length&&(v=new ma(`onBeforeInput`,`beforeinput`,null,n,i),s.push({event:v,listeners:b}),v.data=y)),n6(s,e,r,n,i)}s6(s,t)})}function p6(e,t,n){return{instance:e,listener:t,currentTarget:n}}function m6(e,t){for(var n=t+`Capture`,r=[];e!==null;){var i=e,a=i.stateNode;if((i=i.tag)!==5&&i!==26&&i!==27||a===null||((i=gi(e,n))!=null&&r.unshift(p6(e,i,a)),(i=gi(e,t))!=null&&r.push(p6(e,i,a))),e.tag===3)return r;e=e.return}return[]}function h6(e){if(e===null)return null;do e=e.return;while(e&&e.tag!==5&&e.tag!==27);return e||null}function g6(e,t,n,r,i){for(var a=t._reactName,o=[];n!==null&&n!==r;){var s=n,c=s.alternate,l=s.stateNode;if(s=s.tag,c!==null&&c===r)break;s!==5&&s!==26&&s!==27||l===null||(c=l,i?(l=gi(n,a))!=null&&o.unshift(p6(n,l,c)):i||(l=gi(n,a))!=null&&o.push(p6(n,l,c))),n=n.return}o.length!==0&&e.push({event:t,listeners:o})}var _6=/\r\n?/g,v6=/\u0000|\uFFFD/g;function y6(e){return(typeof e==`string`?e:``+e).replace(_6,`
`).replace(v6,``)}function b6(e,t){return t=y6(t),y6(e)===t}function x6(e,t,n,r,a,o){switch(n){case`children`:if(typeof r==`string`)t===`body`||t===`textarea`&&r===``||ti(e,r);else if(typeof r==`number`||typeof r==`bigint`)t!==`body`&&ti(e,``+r);else return;break;case`className`:pr(e,`class`,r);break;case`tabIndex`:pr(e,`tabindex`,r);break;case`dir`:case`role`:case`viewBox`:case`width`:case`height`:pr(e,n,r);break;case`style`:ii(e,r,o);return;case`data`:if(t!==`object`){pr(e,`data`,r);break}case`src`:case`href`:if(r===``&&(t!==`a`||n!==`href`)||r==null||typeof r==`function`||typeof r==`symbol`||typeof r==`boolean`){e.removeAttribute(n);break}r=ci(r),e.setAttribute(n,r);break;case`action`:case`formAction`:if(typeof r==`function`){e.setAttribute(n,`javascript:throw new Error('A React form was unexpectedly submitted. If you called form.submit() manually, consider using form.requestSubmit() instead. If you\\'re trying to use event.stopPropagation() in a submit event handler, consider also calling event.preventDefault().')`);break}if(typeof o==`function`&&(n===`formAction`?(t!==`input`&&x6(e,t,`name`,a.name,a,null),x6(e,t,`formEncType`,a.formEncType,a,null),x6(e,t,`formMethod`,a.formMethod,a,null),x6(e,t,`formTarget`,a.formTarget,a,null)):(x6(e,t,`encType`,a.encType,a,null),x6(e,t,`method`,a.method,a,null),x6(e,t,`target`,a.target,a,null))),r==null||typeof r==`symbol`||typeof r==`boolean`){e.removeAttribute(n);break}r=ci(r),e.setAttribute(n,r);break;case`onClick`:r!=null&&(e.onclick=li);return;case`onScroll`:r!=null&&$(`scroll`,e);return;case`onScrollEnd`:r!=null&&$(`scrollend`,e);return;case`dangerouslySetInnerHTML`:if(r!=null){if(typeof r!=`object`||!(`__html`in r))throw Error(i(61));if((n=r.__html)!=null){if(a.children!=null)throw Error(i(60));o?.__html!==n&&(e.innerHTML=n)}}break;case`multiple`:e.multiple=r&&typeof r!=`function`&&typeof r!=`symbol`;break;case`muted`:e.muted=r&&typeof r!=`function`&&typeof r!=`symbol`;break;case`suppressContentEditableWarning`:case`suppressHydrationWarning`:case`defaultValue`:case`defaultChecked`:case`innerHTML`:case`ref`:case`autoFocus`:break;case`xlinkHref`:if(r==null||typeof r==`function`||typeof r==`boolean`||typeof r==`symbol`){e.removeAttribute(`xlink:href`);break}n=ci(r),e.setAttributeNS(`http://www.w3.org/1999/xlink`,`xlink:href`,n);break;case`contentEditable`:case`spellCheck`:case`draggable`:case`value`:case`autoReverse`:case`externalResourcesRequired`:case`focusable`:case`preserveAlpha`:r!=null&&typeof r!=`function`&&typeof r!=`symbol`?e.setAttribute(n,r):e.removeAttribute(n);break;case`inert`:case`allowFullScreen`:case`async`:case`autoPlay`:case`controls`:case`credentialless`:case`default`:case`defer`:case`disabled`:case`disablePictureInPicture`:case`disableRemotePlayback`:case`formNoValidate`:case`hidden`:case`loop`:case`noModule`:case`noValidate`:case`open`:case`playsInline`:case`readOnly`:case`required`:case`reversed`:case`scoped`:case`seamless`:case`itemScope`:r&&typeof r!=`function`&&typeof r!=`symbol`?e.setAttribute(n,``):e.removeAttribute(n);break;case`capture`:case`download`:!0===r?e.setAttribute(n,``):!1!==r&&r!=null&&typeof r!=`function`&&typeof r!=`symbol`?e.setAttribute(n,r):e.removeAttribute(n);break;case`cols`:case`rows`:case`size`:case`span`:r!=null&&typeof r!=`function`&&typeof r!=`symbol`&&!isNaN(r)&&1<=r?e.setAttribute(n,r):e.removeAttribute(n);break;case`rowSpan`:case`start`:r==null||typeof r==`function`||typeof r==`symbol`||isNaN(r)?e.removeAttribute(n):e.setAttribute(n,r);break;case`popover`:$(`beforetoggle`,e),$(`toggle`,e),fr(e,`popover`,r);break;case`xlinkActuate`:mr(e,`http://www.w3.org/1999/xlink`,`xlink:actuate`,r);break;case`xlinkArcrole`:mr(e,`http://www.w3.org/1999/xlink`,`xlink:arcrole`,r);break;case`xlinkRole`:mr(e,`http://www.w3.org/1999/xlink`,`xlink:role`,r);break;case`xlinkShow`:mr(e,`http://www.w3.org/1999/xlink`,`xlink:show`,r);break;case`xlinkTitle`:mr(e,`http://www.w3.org/1999/xlink`,`xlink:title`,r);break;case`xlinkType`:mr(e,`http://www.w3.org/1999/xlink`,`xlink:type`,r);break;case`xmlBase`:mr(e,`http://www.w3.org/XML/1998/namespace`,`xml:base`,r);break;case`xmlLang`:mr(e,`http://www.w3.org/XML/1998/namespace`,`xml:lang`,r);break;case`xmlSpace`:mr(e,`http://www.w3.org/XML/1998/namespace`,`xml:space`,r);break;case`is`:fr(e,`is`,r);break;case`innerText`:case`textContent`:return;default:if(!(2<n.length)||n[0]!==`o`&&n[0]!==`O`||n[1]!==`n`&&n[1]!==`N`)n=oi.get(n)||n,fr(e,n,r);else return}ur=!0}function S6(e,t,n,r,a,o){switch(n){case`style`:ii(e,r,o);return;case`dangerouslySetInnerHTML`:if(r!=null){if(typeof r!=`object`||!(`__html`in r))throw Error(i(61));if((n=r.__html)!=null){if(a.children!=null)throw Error(i(60));o?.__html!==n&&(e.innerHTML=n)}}break;case`children`:if(typeof r==`string`)ti(e,r);else if(typeof r==`number`||typeof r==`bigint`)ti(e,``+r);else return;break;case`onScroll`:r!=null&&$(`scroll`,e);return;case`onScrollEnd`:r!=null&&$(`scrollend`,e);return;case`onClick`:r!=null&&(e.onclick=li);return;case`suppressContentEditableWarning`:case`suppressHydrationWarning`:case`innerHTML`:case`ref`:case`innerText`:case`textContent`:return;default:if(!rr.hasOwnProperty(n))e:{if(n[0]===`o`&&n[1]===`n`&&(a=n.endsWith(`Capture`),o=n.slice(2,a?n.length-7:void 0),t=e[mn]||null,typeof(t=t==null?null:t[n])==`function`&&e.removeEventListener(o,t,a),typeof r==`function`)){typeof t!=`function`&&t!==null&&(n in e?e[n]=null:e.hasAttribute(n)&&e.removeAttribute(n)),e.addEventListener(o,r,a);break e}ur=!0,n in e?e[n]=r:!0===r?e.setAttribute(n,``):fr(e,n,r)}return}ur=!0}function C6(e,t,n){switch(t){case`div`:case`span`:case`svg`:case`path`:case`a`:case`g`:case`p`:case`li`:break;case`img`:$(`error`,e),$(`load`,e);var r=!1,a=!1,o;for(o in n)if(n.hasOwnProperty(o)){var s=n[o];if(s!=null)switch(o){case`src`:r=!0;break;case`srcSet`:a=!0;break;case`children`:case`dangerouslySetInnerHTML`:throw Error(i(137,t));default:x6(e,t,o,s,n,null)}}a&&x6(e,t,`srcSet`,n.srcSet,n,null),r&&x6(e,t,`src`,n.src,n,null);return;case`input`:$(`invalid`,e);var c=o=s=a=null,l=null,u=null;for(r in n)if(n.hasOwnProperty(r)){var d=n[r];if(d!=null)switch(r){case`name`:a=d;break;case`type`:s=d;break;case`checked`:l=d;break;case`defaultChecked`:u=d;break;case`value`:o=d;break;case`defaultValue`:c=d;break;case`children`:case`dangerouslySetInnerHTML`:if(d!=null)throw Error(i(137,t));break;default:x6(e,t,r,d,n,null)}}Cr(e,o,c,l,u,s,a,!1);return;case`select`:for(a in $(`invalid`,e),r=s=o=null,n)if(n.hasOwnProperty(a)&&(c=n[a])!=null)switch(a){case`value`:o=c;break;case`defaultValue`:s=c;break;case`multiple`:r=c;default:x6(e,t,a,c,n,null)}t=o,n=s,e.multiple=!!r,t==null?n!=null&&Tr(e,!!r,n,!0):Tr(e,!!r,t,!1);return;case`textarea`:for(s in $(`invalid`,e),o=a=r=null,n)if(n.hasOwnProperty(s)&&(c=n[s])!=null)switch(s){case`value`:r=c;break;case`defaultValue`:a=c;break;case`children`:o=c;break;case`dangerouslySetInnerHTML`:if(c!=null)throw Error(i(91));break;default:x6(e,t,s,c,n,null)}ei(e,r,a,o);return;case`option`:for(l in n)n.hasOwnProperty(l)&&(r=n[l])!=null&&(l===`selected`?e.selected=r&&typeof r!=`function`&&typeof r!=`symbol`:x6(e,t,l,r,n,null));return;case`dialog`:$(`beforetoggle`,e),$(`toggle`,e),$(`cancel`,e),$(`close`,e);break;case`iframe`:case`object`:$(`load`,e);break;case`video`:case`audio`:for(r=0;r<a6.length;r++)$(a6[r],e);break;case`image`:$(`error`,e),$(`load`,e);break;case`details`:$(`toggle`,e);break;case`embed`:case`source`:case`link`:$(`error`,e),$(`load`,e);case`area`:case`base`:case`br`:case`col`:case`hr`:case`keygen`:case`meta`:case`param`:case`track`:case`wbr`:case`menuitem`:for(u in n)if(n.hasOwnProperty(u)&&(r=n[u])!=null)switch(u){case`children`:case`dangerouslySetInnerHTML`:throw Error(i(137,t));default:x6(e,t,u,r,n,null)}return;default:if(ai(t)){for(d in n)n.hasOwnProperty(d)&&(r=n[d])!==void 0&&S6(e,t,d,r,n,void 0);return}}for(c in n)n.hasOwnProperty(c)&&(r=n[c])!=null&&x6(e,t,c,r,n,null)}var w6={};function T6(e,t,n,r){switch(t){case`div`:case`span`:case`svg`:case`path`:case`a`:case`g`:case`p`:case`li`:break;case`input`:var a=null,o=null,s=null,c=null,l=null,u=null,d=null;for(m in n){var f=n[m];if(n.hasOwnProperty(m)&&f!=null)switch(m){case`checked`:case`value`:break;case`defaultValue`:l=f;default:r.hasOwnProperty(m)||x6(e,t,m,null,r,f)}}for(var p in r){var m=r[p];if(f=n[p],r.hasOwnProperty(p)&&(m!=null||f!=null))switch(p){case`type`:m!==f&&(ur=!0),o=m;break;case`name`:m!==f&&(ur=!0),a=m;break;case`checked`:m!==f&&(ur=!0),u=m;break;case`defaultChecked`:m!==f&&(ur=!0),d=m;break;case`value`:m!==f&&(ur=!0),s=m;break;case`defaultValue`:m!==f&&(ur=!0),c=m;break;case`children`:case`dangerouslySetInnerHTML`:if(m!=null)throw Error(i(137,t));break;default:m!==f&&x6(e,t,p,m,r,f)}}Sr(e,s,c,l,u,d,o,a);return;case`select`:for(o in m=s=c=p=null,n)if(l=n[o],n.hasOwnProperty(o)&&l!=null)switch(o){case`value`:break;case`multiple`:m=l;default:r.hasOwnProperty(o)||x6(e,t,o,null,r,l)}for(a in r)if(o=r[a],l=n[a],r.hasOwnProperty(a)&&(o!=null||l!=null))switch(a){case`value`:o!==l&&(ur=!0),p=o;break;case`defaultValue`:o!==l&&(ur=!0),c=o;break;case`multiple`:o!==l&&(ur=!0),s=o;default:o!==l&&x6(e,t,a,o,r,l)}t=c,n=s,r=m,p==null?!!r!=!!n&&(t==null?Tr(e,!!n,n?[]:``,!1):Tr(e,!!n,t,!0)):Tr(e,!!n,p,!1);return;case`textarea`:for(c in m=p=null,n)if(a=n[c],n.hasOwnProperty(c)&&a!=null&&!r.hasOwnProperty(c))switch(c){case`value`:case`children`:break;default:x6(e,t,c,null,r,a)}for(s in r)if(a=r[s],o=n[s],r.hasOwnProperty(s)&&(a!=null||o!=null))switch(s){case`value`:a!==o&&(ur=!0),p=a;break;case`defaultValue`:a!==o&&(ur=!0),m=a;break;case`children`:break;case`dangerouslySetInnerHTML`:if(a!=null)throw Error(i(91));break;default:a!==o&&x6(e,t,s,a,r,o)}Er(e,p,m);return;case`option`:for(var h in n)p=n[h],n.hasOwnProperty(h)&&p!=null&&!r.hasOwnProperty(h)&&(h===`selected`?e.selected=!1:x6(e,t,h,null,r,p));for(l in r)p=r[l],m=n[l],r.hasOwnProperty(l)&&p!==m&&(p!=null||m!=null)&&(l===`selected`?(p!==m&&(ur=!0),e.selected=p&&typeof p!=`function`&&typeof p!=`symbol`):x6(e,t,l,p,r,m));return;case`img`:case`link`:case`area`:case`base`:case`br`:case`col`:case`embed`:case`hr`:case`keygen`:case`meta`:case`param`:case`source`:case`track`:case`wbr`:case`menuitem`:for(var g in n)p=n[g],n.hasOwnProperty(g)&&p!=null&&!r.hasOwnProperty(g)&&x6(e,t,g,null,r,p);for(u in r)if(p=r[u],m=n[u],r.hasOwnProperty(u)&&p!==m&&(p!=null||m!=null))switch(u){case`children`:case`dangerouslySetInnerHTML`:if(p!=null)throw Error(i(137,t));break;default:x6(e,t,u,p,r,m)}return;default:if(ai(t)){for(var _ in n)p=n[_],n.hasOwnProperty(_)&&p!==void 0&&!r.hasOwnProperty(_)&&S6(e,t,_,void 0,r,p);for(d in r)p=r[d],m=n[d],!r.hasOwnProperty(d)||p===m||p===void 0&&m===void 0||S6(e,t,d,p,r,m);return}}for(var v in n)p=n[v],n.hasOwnProperty(v)&&p!=null&&!r.hasOwnProperty(v)&&x6(e,t,v,null,r,p);for(f in r)p=r[f],m=n[f],!r.hasOwnProperty(f)||p===m||p==null&&m==null||x6(e,t,f,p,r,m)}function E6(e){switch(e){case`css`:case`script`:case`font`:case`img`:case`image`:case`input`:case`link`:return!0;default:return!1}}function eb(){if(typeof performance.getEntriesByType==`function`){for(var e=0,t=0,n=performance.getEntriesByType(`resource`),r=0;r<n.length;r++){var i=n[r],a=i.transferSize,o=i.initiatorType,s=i.duration;if(a&&s&&E6(o)){for(o=0,s=i.responseEnd,r+=1;r<n.length;r++){var c=n[r],l=c.startTime;if(l>s)break;var u=c.transferSize,d=c.initiatorType;u&&E6(d)&&(c=c.responseEnd,o+=u*(c<s?1:(s-l)/(c-l)))}if(--r,t+=8*(a+o)/(i.duration/1e3),e++,10<e)break}}if(0<e)return t/e/1e6}return navigator.connection&&typeof(e=navigator.connection.downlink)==`number`?e:5}var tb=null,nb=null;function rb(e){return e.nodeType===9?e:e.ownerDocument}function ib(e){switch(e){case`http://www.w3.org/2000/svg`:return 1;case`http://www.w3.org/1998/Math/MathML`:return 2;default:return 0}}function ab(e,t){if(e===0)switch(t){case`svg`:return 1;case`math`:return 2;default:return 0}return e===1&&t===`foreignObject`?0:e}function ob(e,t,n,r){return n=rb(n).createElement(e),n[pn]=r,n[mn]=t,C6(n,e,t),er(n),n}function sb(e,t){return e===`textarea`||e===`noscript`||typeof t.children==`string`||typeof t.children==`number`||typeof t.children==`bigint`||typeof t.dangerouslySetInnerHTML==`object`&&t.dangerouslySetInnerHTML!==null&&t.dangerouslySetInnerHTML.__html!=null}var cb=null,lb=typeof setTimeout==`function`?setTimeout:void 0,ub=typeof clearTimeout==`function`?clearTimeout:void 0,db=typeof Promise==`function`?Promise:void 0,fb=typeof requestAnimationFrame==`function`?requestAnimationFrame:lb,pb=typeof queueMicrotask==`function`?queueMicrotask:db===void 0?lb:function(e){return db.resolve(null).then(e).catch(mb)};function mb(e){setTimeout(function(){throw e})}function hb(e){return e===`head`}function gb(e,t){var n=t,r=0;do{var i=n.nextSibling;if(e.removeChild(n),i&&i.nodeType===8){if((n=i.data)===`/$`||n===`/&`){if(r===0){e.removeChild(i),w7(t);return}r--}else if(n===`$`||n===`$?`||n===`$~`||n===`$!`||n===`&`)r++;else if(n===`html`)lx(e.ownerDocument.documentElement);else if(n===`head`){n=e.ownerDocument.head,lx(n);for(var a=n.firstChild;a;){var o=a.nextSibling,s=a.nodeName;a[bn]||s===`SCRIPT`||s===`STYLE`||s===`LINK`&&a.rel.toLowerCase()===`stylesheet`||n.removeChild(a),a=o}}else n===`body`&&lx(e.ownerDocument.body)}n=i}while(n);w7(t)}function _b(e,t){var n=e;e=0;do{var r=n.nextSibling;if(n.nodeType===1?t?(n._stashedDisplay=n.style.display,n.style.display=`none`):(n.style.display=n._stashedDisplay||``,n.getAttribute(`style`)===``&&n.removeAttribute(`style`)):n.nodeType===3&&(t?(n._stashedText=n.nodeValue,n.nodeValue=``):n.nodeValue=n._stashedText||``),r&&r.nodeType===8){if((n=r.data)===`/$`){if(e===0)break;e--}else n!==`$`&&n!==`$?`&&n!==`$~`&&n!==`$!`||e++}n=r}while(n)}function vb(e,t,n){if(t=CSS.escape(t)===t?t:`r-`+btoa(t).replace(/=/g,``),e.style.viewTransitionName=t,n!=null&&(e.style.viewTransitionClass=n),(n=getComputedStyle(e)).display===`inline`){if((t=e.getClientRects()).length===1)var r=1;else for(var i=r=0;i<t.length;i++){var a=t[i];0<a.width&&0<a.height&&r++}r===1&&(e=e.style,e.display=t.length===1?`inline-block`:`block`,e.marginTop=`-`+n.paddingTop,e.marginBottom=`-`+n.paddingBottom)}}function yb(e,t){e=e.style,t=t.style;var n=t==null?null:t.hasOwnProperty(`viewTransitionName`)?t.viewTransitionName:t.hasOwnProperty(`view-transition-name`)?t[`view-transition-name`]:null;e.viewTransitionName=n==null||typeof n==`boolean`?``:(``+n).trim(),n=t==null?null:t.hasOwnProperty(`viewTransitionClass`)?t.viewTransitionClass:t.hasOwnProperty(`view-transition-class`)?t[`view-transition-class`]:null,e.viewTransitionClass=n==null||typeof n==`boolean`?``:(``+n).trim(),e.display===`inline-block`&&(t==null?e.display=e.margin=``:(n=t.display,e.display=n==null||typeof n==`boolean`?``:n,(n=t.margin)==null?(n=t.hasOwnProperty(`marginTop`)?t.marginTop:t[`margin-top`],e.marginTop=n==null||typeof n==`boolean`?``:n,t=t.hasOwnProperty(`marginBottom`)?t.marginBottom:t[`margin-bottom`],e.marginBottom=t==null||typeof t==`boolean`?``:t):e.margin=n))}function bb(e,t,n){return n=n.ownerDocument.defaultView,{rect:e,abs:t.position===`absolute`||t.position===`fixed`,clip:t.clipPath!==`none`||t.overflow!==`visible`||t.filter!==`none`||t.mask!==`none`||t.mask!==`none`||t.borderRadius!==`0px`,view:0<=e.bottom&&0<=e.right&&e.top<=n.innerHeight&&e.left<=n.innerWidth}}function xb(e){return bb(e.getBoundingClientRect(),getComputedStyle(e),e)}function Sb(e){var t=e.getBoundingClientRect();t=new DOMRect(t.x+2e4,t.y+2e4,t.width,t.height);var n=getComputedStyle(e);return bb(t,n,e)}function Cb(e){return e.documentElement.clientHeight}function wb(e){this.addEventListener(`load`,e),this.addEventListener(`error`,e)}function Tb(e,t,n,r,i,a,o,s,c){var l=t.nodeType===9?t:t.ownerDocument;try{var u=l.startViewTransition({update:function(){var t=l.defaultView,n=t.navigation&&t.navigation.transition,o=l.fonts.status;r();var s=[];if(o===`loaded`&&(Cb(l),l.fonts.status===`loading`&&s.push(l.fonts.ready)),o=s.length,e!==null)for(var c=e.suspenseyImages,u=0,d=0;d<c.length;d++){var f=c[d];if(!f.complete){var p=f.getBoundingClientRect();if(0<p.bottom&&0<p.right&&p.top<t.innerHeight&&p.left<t.innerWidth){if((u+=o5(f))>l5){s.length=o;break}f=new Promise(wb.bind(f)),s.push(f)}}}if(0<s.length)return t=Promise.race([Promise.all(s),new Promise(function(e){return setTimeout(e,500)})]).then(i,i),(n?Promise.allSettled([n.finished,t]):t).then(a,a);if(i(),n)return n.finished.then(a,a);a()},types:n});l.__reactViewTransition=u;var d=[];return u.ready.then(function(){for(var e=l.documentElement.getAnimations({subtree:!0}),t=0;t<e.length;t++){var n=e[t],r=n.effect,i=r.pseudoElement;if(i!=null&&i.startsWith(`::view-transition`)){d.push(n),n=r.getKeyframes();for(var a=i=void 0,s=!0,c=0;c<n.length;c++){var u=n[c],f=u.width;if(i===void 0)i=f;else if(i!==f){s=!1;break}if(f=u.height,a===void 0)a=f;else if(a!==f){s=!1;break}delete u.width,delete u.height,u.transform===`none`&&delete u.transform}s&&i!==void 0&&a!==void 0&&(r.setKeyframes(n),(s=getComputedStyle(r.target,r.pseudoElement)).width!==i||s.height!==a)&&(s=n[0],s.width=i,s.height=a,s=n[n.length-1],s.width=i,s.height=a,r.setKeyframes(n))}}o()},function(e){l.__reactViewTransition===u&&(l.__reactViewTransition=null);try{if(typeof e==`object`&&e)switch(e.name){case`InvalidStateError`:(e.message===`View transition was skipped because document visibility state is hidden.`||e.message===`Skipping view transition because document visibility state has become hidden.`||e.message===`Skipping view transition because viewport size changed.`||e.message===`Transition was aborted because of invalid state`)&&(e=null)}e!==null&&c(e)}finally{r(),i(),o()}}),u.finished.finally(function(){for(var e=0;e<d.length;e++)d[e].cancel();l.__reactViewTransition===u&&(l.__reactViewTransition=null),s()}),u}catch{return r(),i(),o(),null}}function Eb(e,t){this._scope=document.documentElement,this._selector=`::view-transition-`+e+`(`+t+`)`}Eb.prototype.animate=function(e,t){return t=typeof t==`number`?{duration:t}:E({},t),t.pseudoElement=this._selector,this._scope.animate(e,t)},Eb.prototype.getAnimations=function(){for(var e=this._scope,t=this._selector,n=e.getAnimations({subtree:!0}),r=[],i=0;i<n.length;i++){var a=n[i].effect;a!==null&&a.target===e&&a.pseudoElement===t&&r.push(n[i])}return r},Eb.prototype.getComputedStyle=function(){return getComputedStyle(this._scope,this._selector)};function e8(e){return{name:e,group:new Eb(`group`,e),imagePair:new Eb(`image-pair`,e),old:new Eb(`old`,e),new:new Eb(`new`,e)}}function t8(e){this._fragmentFiber=e,this._observers=this._eventListeners=null}t8.prototype.addEventListener=function(e,t,n){var r=null,i=null;if(!(n!=null&&typeof n!=`boolean`&&(r=n.signal||null)!==null&&r.aborted)){this._eventListeners===null&&(this._eventListeners=[]);var a=this._eventListeners;if(o8(a,e,t,n)===-1){var o=this,s=t;n!=null&&typeof n!=`boolean`&&!0===n.once&&(s=function(r){o.removeEventListener(e,t,n),typeof t==`function`?t.call(this,r):t.handleEvent(r)}),r!==null&&(i=o.removeEventListener.bind(o,e,t,n),r.addEventListener(`abort`,i,{once:!0}),i=r.removeEventListener.bind(r,`abort`,i)),r=i8(n),a.push({type:e,listener:t,optionsOrUseCapture:n,attachedListener:s,cleanup:i}),p(this._fragmentFiber.child,!1,n8,e,s,r)}this._eventListeners=a}};function n8(e,t,n,r){return y(e).addEventListener(t,n,r),!1}t8.prototype.removeEventListener=function(e,t,n){var r=this._eventListeners;if(r!==null&&(t=o8(r,e,t,n))!==-1){var i=r[t];n=i.attachedListener;var a=i.cleanup;i=i8(i.optionsOrUseCapture),p(this._fragmentFiber.child,!1,r8,e,n,i),r.splice(t,1),a!==null&&a()}};function r8(e,t,n,r){return y(e).removeEventListener(t,n,r),!1}function i8(e){return e!=null&&typeof e!=`boolean`&&(!0===e.once||e.signal instanceof AbortSignal)?{capture:e.capture,passive:e.passive}:e}function a8(e){return e==null?`c=0`:typeof e==`boolean`?`c=`+(e?`1`:`0`):`c=`+(e.capture?`1`:`0`)}function o8(e,t,n,r){if(e.length===0)return-1;r=a8(r);for(var i=0;i<e.length;i++){var a=e[i];if(a.type===t&&a.listener===n&&a8(a.optionsOrUseCapture)===r)return i}return-1}t8.prototype.dispatchEvent=function(e){var t=h(this._fragmentFiber);if(t===null)return!0;t=y(t);var n=this._eventListeners;if(n!==null&&0<n.length||!e.bubbles){var r=t.nodeType===9?t.createComment(``):document.createTextNode(``);if(n)for(var i=0;i<n.length;i++){var a=n[i];r.addEventListener(a.type,a.attachedListener,i8(a.optionsOrUseCapture))}if(t.appendChild(r),e=r.dispatchEvent(e),n)for(i=0;i<n.length;i++)a=n[i],r.removeEventListener(a.type,a.attachedListener,i8(a.optionsOrUseCapture));return t.removeChild(r),e}return t.dispatchEvent(e)},t8.prototype.focus=function(e){p(this._fragmentFiber.child,!0,s8,e,void 0,void 0)};function s8(e,t){return e.tag!==6&&(e=y(e),ox(e,t))}t8.prototype.focusLast=function(e){var t=[];p(this._fragmentFiber.child,!0,c8,t,void 0,void 0);for(var n=t.length-1;0<=n&&!s8(t[n],e);n--);};function c8(e,t){return t.push(e),!1}t8.prototype.blur=function(){var e=h(this._fragmentFiber);e!==null&&(e=y(e),(e=rb(e).activeElement)!==null&&p(this._fragmentFiber.child,!1,l8,e,void 0,void 0))};function l8(e,t){return e.tag===6?!1:(e=y(e))===t||e.contains(t)?(t.blur(),!0):!1}t8.prototype.observeUsing=function(e){this._observers===null&&(this._observers=new Set),this._observers.add(e),p(this._fragmentFiber.child,!1,u8,e,void 0,void 0)};function u8(e,t){return e.tag===6||(e=y(e),t.observe(e)),!1}t8.prototype.unobserveUsing=function(e){var t=this._observers;if(t!==null&&t.has(e)){t.delete(e),p(this._fragmentFiber.child,!1,d8,e,void 0,void 0);for(var n=t=0;n<f8.length;n++){var r=f8[n];r.fragmentInstance===this&&r.observer===e?e.unobserve(r.instance):f8[t++]=r}f8.length=t}};function d8(e,t){return e.tag===6||(e=y(e),t.unobserve(e)),!1}var f8=[],p8=!1;function m8(e,t,n){f8.push({fragmentInstance:e,observer:t,instance:n}),p8||(p8=!0,function(e){fb(function(){fb(function(t){return e(t)})})}(function(){p8=!1;var e=f8;f8=[];for(var t=0;t<e.length;t++){var n=e[t];n.observer.unobserve(n.instance)}}))}t8.prototype.getClientRects=function(){var e=[];return p(this._fragmentFiber.child,!1,h8,e,void 0,void 0),e};function h8(e,t){if(e.tag===6){e=e.stateNode;var n=e.ownerDocument.createRange();n.selectNodeContents(e),t.push.apply(t,n.getClientRects())}else e=y(e),t.push.apply(t,e.getClientRects());return!1}t8.prototype.getRootNode=function(e){var t=h(this._fragmentFiber);return t===null?this:y(t).getRootNode(e)},t8.prototype.compareDocumentPosition=function(e){var t=h(this._fragmentFiber);if(t===null)return Node.DOCUMENT_POSITION_DISCONNECTED;var n=[];p(this._fragmentFiber.child,!1,c8,n,void 0,void 0);var r=y(t);if(n.length===0){if(n=r,g(this._fragmentFiber)){e:{for(t=this._fragmentFiber.return;t!==null;){if(t.tag===4){t=t.stateNode.containerInfo;break e}if(t.tag===3||t.tag===5||t.tag===27)break;t=t.return}t=null}t!=null&&(n=t)}t=this._fragmentFiber;var i=r=n.compareDocumentPosition(e);return n===e?i=Node.DOCUMENT_POSITION_CONTAINS:r&Node.DOCUMENT_POSITION_CONTAINED_BY&&((n=_(t)[1])===null?i=Node.DOCUMENT_POSITION_PRECEDING:(e=y(n).compareDocumentPosition(e),i=e===0||e&Node.DOCUMENT_POSITION_FOLLOWING?Node.DOCUMENT_POSITION_FOLLOWING:Node.DOCUMENT_POSITION_PRECEDING)),i|=Node.DOCUMENT_POSITION_IMPLEMENTATION_SPECIFIC}t=y(n[0]),i=y(n[n.length-1]);var a=g(this._fragmentFiber)?t.parentElement:r;if(a==null)return Node.DOCUMENT_POSITION_DISCONNECTED;r=a.compareDocumentPosition(t)&Node.DOCUMENT_POSITION_CONTAINED_BY,a=a.compareDocumentPosition(i)&Node.DOCUMENT_POSITION_CONTAINED_BY;var o=t.compareDocumentPosition(e),s=i.compareDocumentPosition(e),c=o&Node.DOCUMENT_POSITION_CONTAINED_BY||s&Node.DOCUMENT_POSITION_CONTAINED_BY;return s=r&&a&&o&Node.DOCUMENT_POSITION_FOLLOWING&&s&Node.DOCUMENT_POSITION_PRECEDING,(t=r&&t===e||a&&i===e||c||s?Node.DOCUMENT_POSITION_CONTAINED_BY:!r&&t===e||!a&&i===e?Node.DOCUMENT_POSITION_IMPLEMENTATION_SPECIFIC:o)&Node.DOCUMENT_POSITION_DISCONNECTED||t&Node.DOCUMENT_POSITION_IMPLEMENTATION_SPECIFIC||g8(t,this._fragmentFiber,n[0],n[n.length-1],e)?t:Node.DOCUMENT_POSITION_IMPLEMENTATION_SPECIFIC};function g8(e,t,n,r,i){var a=Cn(i);if(e&Node.DOCUMENT_POSITION_CONTAINED_BY){if(n=!!a)e:{for(;a!==null;){if(a.tag===7&&(a===t||a.alternate===t)){n=!0;break e}a=a.return}n=!1}return n}if(e&Node.DOCUMENT_POSITION_CONTAINS){if(a===null)return a=i.ownerDocument,i===a||i===a.documentElement||i===a.body;e:{for(a=t,t=h(t);a!==null;){if(!(a.tag!==5&&a.tag!==3&&a.tag!==27||a!==t&&a.alternate!==t)){a=!0;break e}a=a.return}a=!1}return a}return e&Node.DOCUMENT_POSITION_PRECEDING?((t=!!a)&&!(t=a===n)&&((t=T(n,a,w))===null?t=!1:(p(t,!0,S,a,n),a=b,b=null,t=a!==null)),t):e&Node.DOCUMENT_POSITION_FOLLOWING?((t=!!a)&&!(t=a===r)&&((t=T(r,a,w))===null?t=!1:(p(t,!0,C,a,r),a=b,x=b=null,t=a!==null)),t):!1}function _8(e,t){var n=e.ownerDocument.createRange();n.selectNodeContents(e),e=n.getBoundingClientRect(),window.scrollTo(window.scrollX+e.left,t?window.scrollY+e.top:window.scrollY+e.bottom-window.innerHeight)}t8.prototype.scrollIntoView=function(e){if(typeof e==`object`)throw Error(i(566));var t=[];p(this._fragmentFiber.child,!1,c8,t,void 0,void 0);var n=!1!==e;if(t.length===0){var r=_(this._fragmentFiber);if((r=n?r[1]||r[0]||h(this._fragmentFiber):r[0]||r[1])===null)return;if(r.tag===6){e=y(r),_8(e,n);return}if((r=y(r)).nodeType!==9){if(r.nodeType===11){(n=`host`in r?r.host:null)!==null&&n.scrollIntoView(e);return}r.scrollIntoView(e)}}for(r=n?t.length-1:0;r!==(n?-1:t.length);){var a=t[r];a.tag===6?(a=y(a),_8(a,n)):y(a).scrollIntoView(e),r+=n?-1:1}};function v8(e,t){return e=y(e),y8(e,t),!1}function y8(e,t){e.reactFragments??=new Set,e.reactFragments.add(t)}function b8(e,t){var n=t._eventListeners;if(n!==null)for(var r=0;r<n.length;r++){var i=n[r];e.addEventListener(i.type,i.attachedListener,i8(i.optionsOrUseCapture))}e.nodeType!==3&&((n=t._observers)!==null&&n.forEach(function(n){for(var r=0,i=0;i<f8.length;i++){var a=f8[i];(a.fragmentInstance!==t||a.observer!==n||a.instance!==e)&&(f8[r++]=a)}f8.length=r,n.observe(e)}),y8(e,t))}function x8(e,t){var n=t._eventListeners;if(n!==null)for(var r=0;r<n.length;r++){var i=n[r];e.removeEventListener(i.type,i.attachedListener,i8(i.optionsOrUseCapture))}e.nodeType!==3&&((n=t._observers)!==null&&n.forEach(function(n){typeof n.rootMargin==`string`?m8(t,n,e):n.unobserve(e)}),e.reactFragments!=null&&e.reactFragments.delete(t))}function S8(e){var t=e.firstChild;for(t&&t.nodeType===10&&(t=t.nextSibling);t;){var n=t;switch(t=t.nextSibling,n.nodeName){case`HTML`:case`HEAD`:case`BODY`:S8(n),Sn(n);continue;case`SCRIPT`:case`STYLE`:continue;case`LINK`:if(n.rel.toLowerCase()===`stylesheet`)continue}e.removeChild(n)}}function C8(e,t,n,r){for(;e.nodeType===1;){var i=n;if(e.nodeName.toLowerCase()!==t.toLowerCase()){if(!r&&(e.nodeName!==`INPUT`||e.type!==`hidden`))break}else if(!r){if(t===`input`&&e.type===`hidden`){var a=i.name==null?null:``+i.name;if(i.type===`hidden`&&e.getAttribute(`name`)===a)return e}else return e}else if(!e[bn])switch(t){case`meta`:if(!e.hasAttribute(`itemprop`))break;return e;case`link`:if((a=e.getAttribute(`rel`))===`stylesheet`&&e.hasAttribute(`data-precedence`)||a!==i.rel||e.getAttribute(`href`)!==(i.href==null||i.href===``?null:i.href)||e.getAttribute(`crossorigin`)!==(i.crossOrigin==null?null:i.crossOrigin)||e.getAttribute(`title`)!==(i.title==null?null:i.title))break;return e;case`style`:if(e.hasAttribute(`data-precedence`))break;return e;case`script`:if(((a=e.getAttribute(`src`))!==(i.src==null?null:i.src)||e.getAttribute(`type`)!==(i.type==null?null:i.type)||e.getAttribute(`crossorigin`)!==(i.crossOrigin==null?null:i.crossOrigin))&&a&&e.hasAttribute(`async`)&&!e.hasAttribute(`itemprop`))break;return e;default:return e}if((e=nx(e.nextSibling))===null)break}return null}function w8(e,t,n){if(t===``)return null;for(;e.nodeType!==3;)if((e.nodeType!==1||e.nodeName!==`INPUT`||e.type!==`hidden`)&&!n||(e=nx(e.nextSibling))===null)return null;return e}function T8(e,t){for(;e.nodeType!==8;)if((e.nodeType!==1||e.nodeName!==`INPUT`||e.type!==`hidden`)&&!t||(e=nx(e.nextSibling))===null)return null;return e}function E8(e){return e.data===`$?`||e.data===`$~`}function ex(e){return e.data===`$!`||e.data===`$?`&&e.ownerDocument.readyState!==`loading`}function tx(e,t){var n=e.ownerDocument;if(e.data===`$~`)e._reactRetry=t;else if(e.data!==`$?`||n.readyState!==`loading`)t();else{var r=function(){t(),n.removeEventListener(`DOMContentLoaded`,r)};n.addEventListener(`DOMContentLoaded`,r),e._reactRetry=r}}function nx(e){for(;e!=null;e=e.nextSibling){var t=e.nodeType;if(t===1||t===3)break;if(t===8){if((t=e.data)===`$`||t===`$!`||t===`$?`||t===`$~`||t===`&`||t===`F!`||t===`F`)break;if(t===`/$`||t===`/&`)return null}}return e}var rx=null;function ix(e){e=e.nextSibling;for(var t=0;e;){if(e.nodeType===8){var n=e.data;if(n===`/$`||n===`/&`){if(t===0)return nx(e.nextSibling);t--}else n!==`$`&&n!==`$!`&&n!==`$?`&&n!==`$~`&&n!==`&`||t++}e=e.nextSibling}return null}function ax(e){e=e.previousSibling;for(var t=0;e;){if(e.nodeType===8){var n=e.data;if(n===`$`||n===`$!`||n===`$?`||n===`$~`||n===`&`){if(t===0)return e;t--}else n!==`/$`&&n!==`/&`||t++}e=e.previousSibling}return null}function ox(e,t){function n(){r=!0}if(e.ownerDocument.activeElement===e)return!0;var r=!1;try{e.ownerDocument.addEventListener(`focus`,n,!0),(e.focus||HTMLElement.prototype.focus).call(e,t)}finally{e.ownerDocument.removeEventListener(`focus`,n,!0)}return r}function sx(e,t,n){switch(t=rb(n),e){case`html`:if(!(e=t.documentElement))throw Error(i(452));return e;case`head`:if(!(e=t.head))throw Error(i(453));return e;case`body`:if(!(e=t.body))throw Error(i(454));return e;default:throw Error(i(451))}}function cx(e,t,n){for(var r in n){var i=n[r];n.hasOwnProperty(r)&&i!=null&&x6(e,t,r,null,w6,i)}n.dangerouslySetInnerHTML!=null&&(e.textContent=``),e.onclick===li&&(e.onclick=null),Sn(e)}function lx(e){for(var t=e.attributes;t.length;)e.removeAttributeNode(t[0]);Sn(e)}var ux=new Map,dx=new Set;function fx(e){if(typeof e.getRootNode==`function`){var t=e.getRootNode();if(t.nodeType===9||t.nodeType===11)return t}return e.nodeType===9?e:e.ownerDocument}var px=H.d;H.d={f:function(){var e=px.f(),t=s4();return e||t},r:function(e){var t=wn(e);t!==null&&t.tag===5&&t.type===`form`?_h(t):px.r(e)},D:function(e){px.D(e),hx(`dns-prefetch`,e,null)},C:function(e,t){px.C(e,t),hx(`preconnect`,e,t)},L:function(e,t,n){px.L(e,t,n);var r=mx;if(r&&e&&t){var i=`link[rel="preload"][as="`+xr(t)+`"]`;t===`image`&&n&&n.imageSrcSet?(i+=`[imagesrcset="`+xr(n.imageSrcSet)+`"]`,typeof n.imageSizes==`string`&&(i+=`[imagesizes="`+xr(n.imageSizes)+`"]`)):i+=`[href="`+xr(e)+`"]`;var a=i;switch(t){case`style`:a=_x(e);break;case`script`:a=xx(e)}if(!(ux.has(a)||(e=E({rel:`preload`,href:t===`image`&&n&&n.imageSrcSet?void 0:e,as:t},n),ux.set(a,e),r.querySelector(i)!==null||t===`style`&&r.querySelector(vx(a))||t===`script`&&r.querySelector(Sx(a))))){var o=r.createElement(`link`);C6(o,`link`,e),t===`style`&&(o[xn]=!0,o.onload=o.onerror=function(){tr(o)}),er(o),r.head.appendChild(o)}}},m:function(e,t){px.m(e,t);var n=mx;if(n&&e){var r=t&&typeof t.as==`string`?t.as:`script`,i=`link[rel="modulepreload"][as="`+xr(r)+`"][href="`+xr(e)+`"]`,a=i;switch(r){case`audioworklet`:case`paintworklet`:case`serviceworker`:case`sharedworker`:case`worker`:case`script`:a=xx(e)}if(!ux.has(a)&&(e=E({rel:`modulepreload`,href:e},t),ux.set(a,e),n.querySelector(i)===null)){switch(r){case`audioworklet`:case`paintworklet`:case`serviceworker`:case`sharedworker`:case`worker`:case`script`:if(n.querySelector(Sx(a)))return}r=n.createElement(`link`),C6(r,`link`,e),er(r),n.head.appendChild(r)}}},X:function(e,t){px.X(e,t);var n=mx;if(n&&e){var r=En(n).hoistableScripts,i=xx(e),a=r.get(i);a||((a=n.querySelector(Sx(i)))||(e=E({src:e,async:!0},t),(t=ux.get(i))&&Ex(e,t),a=n.createElement(`script`),er(a),C6(a,`link`,e),n.head.appendChild(a)),a={type:`script`,instance:a,count:1,state:null},r.set(i,a))}},S:function(e,t,n){px.S(e,t,n);var r=mx;if(r&&e){var i=En(r).hoistableStyles,a=_x(e);t||=`default`;var o=i.get(a);if(!o){var s={loading:0,preload:null};if(o=r.querySelector(vx(a)))s.loading=5;else{e=E({rel:`stylesheet`,href:e,"data-precedence":t},n),(n=ux.get(a))&&Tx(e,n);var c=o=r.createElement(`link`);er(c),C6(c,`link`,e),c._p=new Promise(function(e,t){c.onload=e,c.onerror=t}),c.addEventListener(`load`,function(){s.loading|=1}),c.addEventListener(`error`,function(){s.loading|=2}),s.loading|=4,wx(o,t,r)}o={type:`stylesheet`,instance:o,count:1,state:s},i.set(a,o)}}},M:function(e,t){px.M(e,t);var n=mx;if(n&&e){var r=En(n).hoistableScripts,i=xx(e),a=r.get(i);a||((a=n.querySelector(Sx(i)))||(e=E({src:e,async:!0,type:`module`},t),(t=ux.get(i))&&Ex(e,t),a=n.createElement(`script`),er(a),C6(a,`link`,e),n.head.appendChild(a)),a={type:`script`,instance:a,count:1,state:null},r.set(i,a))}}};var mx=typeof document>`u`?null:document;function hx(e,t,n){var r=mx;if(r&&typeof t==`string`&&t){var i=xr(t);i=`link[rel="`+e+`"][href="`+i+`"]`,typeof n==`string`&&(i+=`[crossorigin="`+n+`"]`),dx.has(i)||(dx.add(i),e={rel:e,crossOrigin:n,href:t},r.querySelector(i)===null&&(t=r.createElement(`link`),C6(t,`link`,e),er(t),r.head.appendChild(t)))}}function gx(e,t,n,r){var a=(a=me.current)?fx(a):null;if(!a)throw Error(i(446));switch(e){case`meta`:case`title`:return null;case`style`:return typeof n.precedence==`string`&&typeof n.href==`string`?(n=_x(n.href),t=En(a).hoistableStyles,(r=t.get(n))||(r={type:`style`,instance:null,count:0,state:null},t.set(n,r)),r):{type:`void`,instance:null,count:0,state:null};case`link`:if(n.rel===`stylesheet`&&typeof n.href==`string`&&typeof n.precedence==`string`){e=_x(n.href);var o=En(a).hoistableStyles,s=o.get(e);if(s||(a=a.ownerDocument||a,s={type:`stylesheet`,instance:null,count:0,state:{loading:0,preload:null}},o.set(e,s),(o=a.querySelector(vx(e)))?o._p||(s.instance=o,s.state.loading=5):((o=ux.get(e))||(o={rel:`preload`,as:`style`,href:n.href,crossOrigin:n.crossOrigin,integrity:n.integrity,media:n.media,hrefLang:n.hrefLang,referrerPolicy:n.referrerPolicy},ux.set(e,o)),bx(a,e,o,s.state))),t&&r===null)throw Error(i(528,``));return s}if(t&&r!==null)throw Error(i(529,``));return null;case`script`:return t=n.async,typeof(n=n.src)==`string`&&t&&typeof t!=`function`&&typeof t!=`symbol`?(n=xx(n),t=En(a).hoistableScripts,(r=t.get(n))||(r={type:`script`,instance:null,count:0,state:null},t.set(n,r)),r):{type:`void`,instance:null,count:0,state:null};default:throw Error(i(444,e))}}function _x(e){return`href="`+xr(e)+`"`}function vx(e){return`link[rel="stylesheet"][`+e+`]`}function yx(e){return E({},e,{"data-precedence":e.precedence,precedence:null})}function bx(e,t,n,r){if(t=e.querySelector(`link[rel="preload"][as="style"][`+t+`]`)){if(!0!==t[xn]){r.loading=1;return}}else t=e.createElement(`link`),t[xn]=!0,t.onload=t.onerror=tr.bind(null,t),C6(t,`link`,n),er(t),e.head.appendChild(t);r.preload=t,t.addEventListener(`load`,function(){return r.loading|=1}),t.addEventListener(`error`,function(){return r.loading|=2})}function xx(e){return`[src="`+xr(e)+`"]`}function Sx(e){return`script[async]`+e}function Cx(e,t,n){if(t.count++,t.instance===null)switch(t.type){case`style`:var r=e.querySelector(`style[data-href~="`+xr(n.href)+`"]`);if(r)return t.instance=r,er(r),r;var a=E({},n,{"data-href":n.href,"data-precedence":n.precedence,href:null,precedence:null});return r=(e.ownerDocument||e).createElement(`style`),er(r),C6(r,`style`,a),wx(r,n.precedence,e),t.instance=r;case`stylesheet`:a=_x(n.href);var o=e.querySelector(vx(a));if(o)return t.state.loading|=4,t.instance=o,er(o),o;r=yx(n),(a=ux.get(a))&&Tx(r,a),o=(e.ownerDocument||e).createElement(`link`),er(o);var s=o;return s._p=new Promise(function(e,t){s.onload=e,s.onerror=t}),C6(o,`link`,r),t.state.loading|=4,wx(o,n.precedence,e),t.instance=o;case`script`:return o=xx(n.src),(a=e.querySelector(Sx(o)))?(t.instance=a,er(a),a):(r=n,(a=ux.get(o))&&(r=E({},n),Ex(r,a)),e=e.ownerDocument||e,a=e.createElement(`script`),er(a),C6(a,`link`,r),e.head.appendChild(a),t.instance=a);case`void`:return null;default:throw Error(i(443,t.type))}else t.type===`stylesheet`&&!(t.state.loading&4)&&(r=t.instance,t.state.loading|=4,wx(r,n.precedence,e));return t.instance}function wx(e,t,n){for(var r=n.querySelectorAll(`link[rel="stylesheet"][data-precedence],style[data-precedence]`),i=r.length?r[r.length-1]:null,a=i,o=0;o<r.length;o++){var s=r[o];if(s.dataset.precedence===t)a=s;else if(a!==i)break}a?a.parentNode.insertBefore(e,a.nextSibling):(t=n.nodeType===9?n.head:n).insertBefore(e,t.firstChild)}function Tx(e,t){e.crossOrigin??=t.crossOrigin,e.referrerPolicy??=t.referrerPolicy,e.title??=t.title}function Ex(e,t){e.crossOrigin??=t.crossOrigin,e.referrerPolicy??=t.referrerPolicy,e.integrity??=t.integrity}var e5=null;function t5(e,t,n){if(e5===null){var r=new Map,i=e5=new Map;i.set(n,r)}else i=e5,(r=i.get(n))||(r=new Map,i.set(n,r));if(r.has(e))return r;for(r.set(e,null),n=n.getElementsByTagName(e),i=0;i<n.length;i++){var a=n[i];if(!(a[bn]||a[pn]||e===`link`&&a.getAttribute(`rel`)===`stylesheet`)&&a.namespaceURI!==`http://www.w3.org/2000/svg`){var o=a.getAttribute(t)||``;o=e+o;var s=r.get(o);s?s.push(a):r.set(o,[a])}}return r}function n5(e,t,n){(e=e.ownerDocument||e).head.insertBefore(n,t===`title`?e.querySelector(`head > title`):null)}function r5(e,t,n){if(n===1||t.itemProp!=null)return!1;switch(e){case`meta`:case`title`:return!0;case`style`:if(typeof t.precedence!=`string`||typeof t.href!=`string`||t.href===``)break;return!0;case`link`:if(typeof t.rel!=`string`||typeof t.href!=`string`||t.href===``||t.onLoad||t.onError)break;return t.rel!==`stylesheet`||(e=t.disabled,typeof t.precedence==`string`&&e==null);case`script`:if(t.async&&typeof t.async!=`function`&&typeof t.async!=`symbol`&&!t.onLoad&&!t.onError&&t.src&&typeof t.src==`string`)return!0}return!1}function i5(e,t){return e===`img`&&t.src!=null&&t.src!==``&&t.onLoad==null&&t.loading!==`lazy`}function a5(e){return!(e.type===`stylesheet`&&!(e.state.loading&3))}function o5(e){return(e.width||100)*(e.height||100)*(typeof devicePixelRatio==`number`?devicePixelRatio:1)*.25}function s5(e,t){typeof t.decode==`function`&&(e.imgCount++,t.complete||(e.imgBytes+=o5(t),e.suspenseyImages.push(t)),e=p5.bind(e),t.decode().then(e,e))}function c5(e,t,n,r){if(n.type===`stylesheet`&&(typeof r.media!=`string`||!1!==matchMedia(r.media).matches)&&!(n.state.loading&4)){if(n.instance===null){var i=_x(r.href),a=t.querySelector(vx(i));if(a){typeof(t=a._p)==`object`&&t&&typeof t.then==`function`&&(e.count++,e=f5.bind(e),t.then(e,e)),n.state.loading|=4,n.instance=a,er(a);return}a=t.ownerDocument||t,r=yx(r),(i=ux.get(i))&&Tx(r,i),a=a.createElement(`link`),er(a);var o=a;o._p=new Promise(function(e,t){o.onload=e,o.onerror=t}),C6(a,`link`,r),n.instance=a}e.stylesheets===null&&(e.stylesheets=new Map),e.stylesheets.set(n,t),(t=n.state.preload)&&!(n.state.loading&3)&&(e.count++,n=f5.bind(e),t.addEventListener(`load`,n),t.addEventListener(`error`,n))}}var l5=0;function u5(e,t){return e.stylesheets&&e.count===0&&h5(e,e.stylesheets),0<e.count||0<e.imgCount?function(n){var r=setTimeout(function(){if(e.stylesheets&&h5(e,e.stylesheets),e.unsuspend){var t=e.unsuspend;e.unsuspend=null,t()}},6e4+t);0<e.imgBytes&&l5===0&&(l5=62500*eb());var i=setTimeout(function(){if(e.waitingForImages=!1,e.count===0&&(e.stylesheets&&h5(e,e.stylesheets),e.unsuspend)){var t=e.unsuspend;e.unsuspend=null,t()}},(e.imgBytes>l5?50:800)+t);return e.unsuspend=n,function(){e.unsuspend=null,clearTimeout(r),clearTimeout(i)}}:null}function d5(e){if(e.count===0&&(e.imgCount===0||!e.waitingForImages)){if(e.stylesheets)h5(e,e.stylesheets);else if(e.unsuspend){var t=e.unsuspend;e.unsuspend=null,t()}}}function f5(){this.count--,d5(this)}function p5(){this.imgCount--,d5(this)}var m5=null;function h5(e,t){e.stylesheets=null,e.unsuspend!==null&&(e.count++,m5=new Map,t.forEach(g5,e),m5=null,f5.call(e))}function g5(e,t){if(!(t.state.loading&4)){var n=m5.get(e);if(n)var r=n.get(null);else{n=new Map,m5.set(e,n);for(var i=e.querySelectorAll(`link[data-precedence],style[data-precedence]`),a=0;a<i.length;a++){var o=i[a];(o.nodeName===`LINK`||o.getAttribute(`media`)!==`not all`)&&(n.set(o.dataset.precedence,o),r=o)}r&&n.set(null,r)}i=t.instance,o=i.getAttribute(`data-precedence`),(a=n.get(o)||r)===r&&n.set(null,i),n.set(o,i),this.count++,r=f5.bind(this),i.addEventListener(`load`,r),i.addEventListener(`error`,r),a?a.parentNode.insertBefore(i,a.nextSibling):(e=e.nodeType===9?e.head:e).insertBefore(i,e.firstChild),t.state.loading|=4}}var _5={$$typeof:P,Provider:null,Consumer:null,_currentValue:le,_currentValue2:le,_threadCount:0};function v5(e,t,n,r,i,a,o,s,c){this.tag=1,this.containerInfo=e,this.pingCache=this.current=this.pendingChildren=null,this.timeoutHandle=-1,this.callbackNode=this.next=this.pendingContext=this.context=this.cancelPendingCommit=null,this.callbackPriority=0,this.expirationTimes=tn(-1),this.entangledLanes=this.shellSuspendCounter=this.errorRecoveryDisabledLanes=this.expiredLanes=this.warmLanes=this.pingedLanes=this.suspendedLanes=this.pendingLanes=0,this.entanglements=tn(0),this.hiddenUpdates=tn(null),this.identifierPrefix=r,this.onUncaughtError=i,this.onCaughtError=a,this.onRecoverableError=o,this.pooledCache=null,this.pooledCacheLanes=0,this.formState=c,this.transitionTypes=null,this.incompleteTransitions=new Map}function y5(e,t,n,r,i,a,o,s,c,l,u,d){return e=new v5(e,t,n,o,c,l,u,d,s),t=1,!0===a&&(t|=24),a=bc(3,null,null,t),e.current=a,a.stateNode=e,t=yu(),t.refCount++,e.pooledCache=t,t.refCount++,a.memoizedState={element:r,isDehydrated:n,cache:t},ef(a),e}function b5(e,t,n,r,i,a){i=function(e){return e?e=vc:vc}(i),r.context===null?r.context=i:r.pendingContext=i,r=nf(t),r.payload={element:n},(a=a===void 0?null:a)!==null&&(r.callback=a),(n=rf(e,r,t))!==null&&(n4(n,e,t),af(n,e,t))}function x5(e,t){if((e=e.memoizedState)!==null&&e.dehydrated!==null){var n=e.retryLane;e.retryLane=n!==0&&n<t?n:t}}function S5(e,t){x5(e,t),(e=e.alternate)&&x5(e,t)}function C5(e){if(e.tag===13||e.tag===31){var t=hc(e,67108864);t!==null&&n4(t,e,67108864),S5(e,67108864)}}function w5(e){if(e.tag===13||e.tag===31){var t=E2();t=cn(t);var n=hc(e,t);n!==null&&n4(n,e,t),S5(e,t)}}var T5=!0;function E5(e,t,n,r){var i=V.T;V.T=null;var a=H.p;try{H.p=2,t7(e,t,n,r)}finally{H.p=a,V.T=i}}function e7(e,t,n,r){var i=V.T;V.T=null;var a=H.p;try{H.p=8,t7(e,t,n,r)}finally{H.p=a,V.T=i}}function t7(e,t,n,r){if(T5){var i=n7(r);if(i===null)f6(e,t,r,r7,n),m7(e,r);else if(g7(i,e,t,n,r))r.stopPropagation();else if(m7(e,r),t&4&&-1<p7.indexOf(e)){for(;i!==null;){var a=wn(i);if(a!==null)switch(a.tag){case 3:if((a=a.stateNode).current.memoizedState.isDehydrated){var o=St(a.pendingLanes);if(o!==0){var s=a;for(s.pendingLanes|=2,s.entangledLanes|=2;o;){var c=1<<31-gt(o);s.entanglements[1]|=c,o&=~c}b3(a),!(_y&6)&&(d2=it()+500,x3(0,!1))}}break;case 31:case 13:(s=hc(a,2))!==null&&n4(s,a,2),s4(),S5(a,2)}if((a=n7(r))===null&&f6(e,t,r,r7,n),a===i)break;i=a}i!==null&&r.stopPropagation()}else f6(e,t,r,null,n)}}function n7(e){return e=di(e),i7(e)}var r7=null;function i7(e){if(r7=null,(e=Cn(e))!==null){var t=a(e);if(t===null)e=null;else{var n=t.tag;if(n===13){if((e=o(t))!==null)return e;e=null}else if(n===31){if((e=s(t))!==null)return e;e=null}else if(n===3){if(t.stateNode.current.memoizedState.isDehydrated)return t.tag===3?t.stateNode.containerInfo:null;e=null}else t!==e&&(e=null)}}return r7=e,null}function a7(e){switch(e){case`beforetoggle`:case`cancel`:case`click`:case`close`:case`contextmenu`:case`copy`:case`cut`:case`auxclick`:case`dblclick`:case`dragend`:case`dragstart`:case`drop`:case`focusin`:case`focusout`:case`input`:case`invalid`:case`keydown`:case`keypress`:case`keyup`:case`mousedown`:case`mouseup`:case`paste`:case`pause`:case`play`:case`pointercancel`:case`pointerdown`:case`pointerup`:case`ratechange`:case`reset`:case`seeked`:case`submit`:case`toggle`:case`touchcancel`:case`touchend`:case`touchstart`:case`volumechange`:case`change`:case`selectionchange`:case`textInput`:case`compositionstart`:case`compositionend`:case`compositionupdate`:case`beforeblur`:case`afterblur`:case`beforeinput`:case`blur`:case`fullscreenchange`:case`fullscreenerror`:case`focus`:case`hashchange`:case`popstate`:case`select`:case`selectstart`:return 2;case`drag`:case`dragenter`:case`dragexit`:case`dragleave`:case`dragover`:case`mousemove`:case`mouseout`:case`mouseover`:case`pointermove`:case`pointerout`:case`pointerover`:case`resize`:case`scroll`:case`touchmove`:case`wheel`:case`mouseenter`:case`mouseleave`:case`pointerenter`:case`pointerleave`:return 8;case`message`:switch(at()){case ot:return 2;case st:return 8;case ct:case lt:return 32;case ut:return 268435456;default:return 32}default:return 32}}var o7=!1,s7=null,c7=null,l7=null,u7=new Map,d7=new Map,f7=[],p7=`mousedown mouseup touchcancel touchend touchstart auxclick dblclick pointercancel pointerdown pointerup dragend dragstart drop compositionend compositionstart keydown keypress keyup input textInput copy cut paste click change contextmenu reset`.split(` `);function m7(e,t){switch(e){case`focusin`:case`focusout`:s7=null;break;case`dragenter`:case`dragleave`:c7=null;break;case`mouseover`:case`mouseout`:l7=null;break;case`pointerover`:case`pointerout`:u7.delete(t.pointerId);break;case`gotpointercapture`:case`lostpointercapture`:d7.delete(t.pointerId)}}function h7(e,t,n,r,i,a){return e===null||e.nativeEvent!==a?(e={blockedOn:t,domEventName:n,eventSystemFlags:r,nativeEvent:a,targetContainers:[i]},t!==null&&(t=wn(t))!==null&&C5(t),e):(e.eventSystemFlags|=r,t=e.targetContainers,i!==null&&t.indexOf(i)===-1&&t.push(i),e)}function g7(e,t,n,r,i){switch(t){case`focusin`:return s7=h7(s7,e,t,n,r,i),!0;case`dragenter`:return c7=h7(c7,e,t,n,r,i),!0;case`mouseover`:return l7=h7(l7,e,t,n,r,i),!0;case`pointerover`:var a=i.pointerId;return u7.set(a,h7(u7.get(a)||null,e,t,n,r,i)),!0;case`gotpointercapture`:return a=i.pointerId,d7.set(a,h7(d7.get(a)||null,e,t,n,r,i)),!0}return!1}function _7(e){var t=Cn(e.target);if(t!==null){var n=a(t);if(n!==null){if((t=n.tag)===13){if((t=o(n))!==null){e.blockedOn=t,dn(e.priority,function(){w5(n)});return}}else if(t===31){if((t=s(n))!==null){e.blockedOn=t,dn(e.priority,function(){w5(n)});return}}else if(t===3&&n.stateNode.current.memoizedState.isDehydrated){e.blockedOn=n.tag===3?n.stateNode.containerInfo:null;return}}}e.blockedOn=null}function v7(e){if(e.blockedOn!==null)return!1;for(var t=e.targetContainers;0<t.length;){var n=n7(e.nativeEvent);if(n===null){n=e.nativeEvent;var r=new n.constructor(n.type,n);ui=r,n.target.dispatchEvent(r),ui=null}else return(t=wn(n))!==null&&C5(t),e.blockedOn=n,!1;t.shift()}return!0}function y7(e,t,n){v7(e)&&n.delete(t)}function b7(){o7=!1,s7!==null&&v7(s7)&&(s7=null),c7!==null&&v7(c7)&&(c7=null),l7!==null&&v7(l7)&&(l7=null),u7.forEach(y7),d7.forEach(y7)}function x7(e,n){e.blockedOn===n&&(e.blockedOn=null,o7||(o7=!0,t.unstable_scheduleCallback(t.unstable_NormalPriority,b7)))}var S7=null;function C7(e){S7!==e&&(S7=e,t.unstable_scheduleCallback(t.unstable_NormalPriority,function(){S7===e&&(S7=null);for(var t=0;t<e.length;t+=3){var n=e[t],r=e[t+1],i=e[t+2];if(typeof r!=`function`){if(i7(r||n)===null)continue;break}var a=wn(n);a!==null&&(e.splice(t,3),t-=3,hh(a,{pending:!0,data:i,method:n.method,action:r},r,i))}}))}function w7(e){function t(t){return x7(t,e)}s7!==null&&x7(s7,e),c7!==null&&x7(c7,e),l7!==null&&x7(l7,e),u7.forEach(t),d7.forEach(t);for(var n=0;n<f7.length;n++){var r=f7[n];r.blockedOn===e&&(r.blockedOn=null)}for(;0<f7.length&&(n=f7[0]).blockedOn===null;)_7(n),n.blockedOn===null&&f7.shift();if((n=(e.ownerDocument||e).$$reactFormReplay)!=null)for(r=0;r<n.length;r+=3){var i=n[r],a=n[r+1],o=i[mn]||null;if(typeof a==`function`)o||C7(n);else if(o){var s=null;if(a&&a.hasAttribute(`formAction`)){if(i=a,o=a[mn]||null)s=o.formAction;else if(i7(i)!==null)continue}else s=o.action;typeof s==`function`?n[r+1]=s:(n.splice(r,3),r-=3),C7(n)}}}function T7(){function e(e){e.canIntercept&&e.info===`react-transition`&&e.intercept({handler:function(){return new Promise(function(e){return i=e})},focusReset:`manual`,scroll:`manual`})}function t(){i!==null&&(i(),i=null),r||setTimeout(n,20)}function n(){if(!r&&!navigation.transition){var e=navigation.currentEntry;e&&e.url!=null&&navigation.navigate(e.url,{state:e.getState(),info:`react-transition`,history:`replace`})}}if(typeof navigation==`object`){var r=!1,i=null;return navigation.addEventListener(`navigate`,e),navigation.addEventListener(`navigatesuccess`,t),navigation.addEventListener(`navigateerror`,t),setTimeout(n,100),function(){r=!0,navigation.removeEventListener(`navigate`,e),navigation.removeEventListener(`navigatesuccess`,t),navigation.removeEventListener(`navigateerror`,t),i!==null&&(i(),i=null)}}}function E7(e){this._internalRoot=e}e9.prototype.render=E7.prototype.render=function(e){var t=this._internalRoot;if(t===null)throw Error(i(409));b5(t.current,E2(),e,t,null,null)},e9.prototype.unmount=E7.prototype.unmount=function(){var e=this._internalRoot;if(e!==null){this._internalRoot=null;var t=e.containerInfo;b5(e.current,2,null,e,null,null),s4(),t[hn]=null}};function e9(e){this._internalRoot=e}e9.prototype.unstable_scheduleHydration=function(e){if(e){var t=un();e={blockedOn:null,target:e,priority:t};for(var n=0;n<f7.length&&t!==0&&t<f7[n].priority;n++);f7.splice(n,0,e),n===0&&_7(e)}};var t9=n.version;if(t9!==`19.3.1`)throw Error(i(527,t9,`19.3.1`));H.findDOMNode=function(e){var t=e._reactInternals;if(t===void 0)throw typeof e.render==`function`?Error(i(188)):(e=Object.keys(e).join(`,`),Error(i(268,e)));return e=l(t),e=e===null?null:d(e),e=e===null?null:e.stateNode};var n9={bundleType:0,version:`19.3.1`,rendererPackageName:`react-dom`,currentDispatcherRef:V,reconcilerVersion:`19.3.1`};if(typeof __REACT_DEVTOOLS_GLOBAL_HOOK__<`u`){var r9=__REACT_DEVTOOLS_GLOBAL_HOOK__;if(!r9.isDisabled&&r9.supportsFiber)try{pt=r9.inject(n9),mt=r9}catch{}}e.createRoot=function(e,t){if(!e||e.nodeType!==1&&e.nodeType!==9&&e.nodeType!==11)throw Error(i(299));var n=!1,r=``,a=dg,o=fg,s=pg;return t!=null&&(!0===t.unstable_strictMode&&(n=!0),t.identifierPrefix!==void 0&&(r=t.identifierPrefix),t.onUncaughtError!==void 0&&(a=t.onUncaughtError),t.onCaughtError!==void 0&&(o=t.onCaughtError),t.onRecoverableError!==void 0&&(s=t.onRecoverableError)),t=y5(e,1,!1,null,null,n,r,null,a,o,s,T7),e[hn]=t.current,u6(e),new E7(t)}})),g=o(((e,t)=>{function n(){if(typeof __REACT_DEVTOOLS_GLOBAL_HOOK__<`u`&&typeof __REACT_DEVTOOLS_GLOBAL_HOOK__.checkDCE==`function`)try{__REACT_DEVTOOLS_GLOBAL_HOOK__.checkDCE(n)}catch(e){console.error(e)}}n(),t.exports=h()})),_=c(u(),1),v=g();(function(){let e=new URLSearchParams(location.search),t=e.get(`token`);if(!t)return;document.cookie=`vivat_token=`+encodeURIComponent(t)+`; SameSite=Strict; Path=/`,e.delete(`token`);let n=e.toString();history.replaceState(null,``,location.pathname+(n?`?`+n:``)+location.hash)})();var y=class extends Error{status;constructor(e,t){super(t),this.status=e}};async function b(e,t){let n=await fetch(e,t),r=await n.text(),i=r;try{i=JSON.parse(r)}catch{}if(!n.ok){let e=i&&typeof i==`object`&&i.error||n.status+` `+r.slice(0,300);throw new y(n.status,String(e))}return i}var x=e=>b(e),S=e=>({method:`POST`,headers:{"content-type":`application/json`},body:JSON.stringify(e??{})}),C=(e,t)=>b(e,S(t)),w=(e,t)=>b(e,{...S(t),method:`PUT`}),T=e=>b(e,{method:`DELETE`}),E=e=>`/api/assets/`+encodeURIComponent(e)+`/blob`,D=e=>`asset:`+e,O=(e,t={})=>C(`/api/tool/`+encodeURIComponent(e),{args:t}),k=new Set([`succeeded`,`failed`,`canceled`,`interrupted`]);function A(e){return e<1024?e+` B`:e<1048576?(e/1024).toFixed(1)+` KB`:e<0x40000000?(e/1048576).toFixed(1)+` MB`:(e/0x40000000).toFixed(2)+` GB`}function j(e){if(!e)return``;let t=new Date(e);return isNaN(t.getTime())?e:t.toLocaleString()}var M=o((e=>{var t=Symbol.for(`react.transitional.element`);function n(e,n,r){var i=null;if(r!==void 0&&(i=``+r),n.key!==void 0&&(i=``+n.key),`key`in n)for(var a in r={},n)a!==`key`&&(r[a]=n[a]);else r=n;return n=r.ref,{$$typeof:t,type:e,key:i,ref:n===void 0?null:n,props:r}}e.Fragment=Symbol.for(`react.fragment`),e.jsx=n,e.jsxs=n})),N=o(((e,t)=>{t.exports=M()}))(),P=_.createContext(()=>{});function ee(){return _.useContext(P)}function te({children:e}){let[t,n]=_.useState([]),r=_.useCallback((e,t=``)=>{let r=Date.now()+Math.random();n(n=>[...n,{id:r,text:e,kind:t}]),setTimeout(()=>n(e=>e.filter(e=>e.id!==r)),t===`err`?9e3:3500)},[]);return N.jsxs(P.Provider,{value:r,children:[e,N.jsx(`div`,{className:`toast-stack`,children:t.map(e=>N.jsx(`div`,{className:`toast `+e.kind,children:e.text},e.id))})]})}function F(e){return e instanceof Error?e.message:String(e)}var ne=`vivat.lang`;function I(){try{let e=localStorage.getItem(ne);if(e===`en`||e===`zh`)return e}catch{}let e=typeof navigator<`u`?navigator:null,t=e?e.languages&&e.languages.length?e.languages:[e.language||``]:[];for(let e of t){let t=String(e).toLowerCase();if(t.startsWith(`zh`))return`zh`;if(t.startsWith(`en`))return`en`}return`en`}var L=`en`,re={生成:`Generate`,"生成图像、视频、音频与文本":`Generate images, video, audio and text`,对话:`Chat`,"和媒体 Agent 一起工作":`Work with the media agent`,作品:`Library`,资产:`Assets`,"资产库：明确保留的作品与素材":`Asset library: works and references you explicitly kept`,作品库与任务记录:`Media library and task history`,"任务记录：执行状态、进度与费用":`Task records: status, progress and cost`,"{n} 条执行记录":`{n} task record(s)`,项目:`Projects`,项目时间线与剪辑:`Project timelines and editing`,"项目时间线与剪辑（可复用资源）":`Projects and timelines (reusable resources)`,设置:`Settings`,本地模型:`Local models`,"本地模型（资源）":`Local models (resources)`,"本地模型是资源：安装/移除只影响本机模型文件，不会自动建索引或修改资产库；嵌入索引仍需在资产页显式建立。":`Local models are resources: install/remove only affects local model files — it never builds the index or changes the asset library; build the embedding index explicitly from the Assets page.`,"本地语音识别 (ASR)":`Local speech recognition (ASR)`,"SenseVoice-Small，本地转写默认模型":`SenseVoice-Small — default local transcription model`,"本地嵌入模型 (Embedding)":`Local embedding model`,"EmbeddingGemma 2 q4；安装模型不会自动建立索引，索引仍需显式建立":`EmbeddingGemma 2 q4 — installing the model never builds the index; indexing stays explicit`,"本地抠图模型 (Cutout)":`Local cutout model`,没有已注册的模型:`No registered models`,已安装:`Installed`,未安装:`Not installed`,"处理中…":`Working…`,移除:`Remove`,"安装中…":`Installing…`,安装:`Install`,"已安装 {id}":`Installed {id}`,"已移除 {id}":`Removed {id}`,"供应商、工具与用量":`Providers, tools and usage`,"供应商、本地模型、工具与存储（资源）":`Providers, local models, tools and storage (resources)`,主导航:`Main navigation`,本地服务已连接:`Local service connected`,本地服务未连接:`Local service unavailable`,离线:`offline`,"主题：跟随系统":`Theme: system`,"主题：浅色":`Theme: light`,"主题：深色":`Theme: dark`,切换语言:`Switch language (English / 中文)`,"所有修改会保存在本地。":`Everything is stored locally.`,打开:`Open`,"Agent 定义":`Agent`,"选择 Agent 定义":`Choose the agent definition`,"跟随会话 / 默认":`Session / default`,关闭:`Close`,取消:`Cancel`,确定:`OK`,保存:`Save`,删除:`Delete`,复制:`Copy`,重置:`Reset`,刷新:`Refresh`,搜索:`Search`,"加载中…":`Loading…`,"正在载入…":`Loading…`,"没有匹配的结果。":`Nothing matches.`,可选:`Optional`,默认:`Default`,不限:`No limit`,中文:`中文`,英文:`English`,"写下你想看到的画面、声音或文字。":`Describe the picture, sound or text you want to see.`,图像:`Image`,视频帧:`Video frame`,提示词:`Prompt`,关键词:`keyword`,视频:`Video`,音频:`Audio`,转写:`Transcribe`,文本:`Text`,能力:`Capability`,"清晨的手冲咖啡，窗边暖光，胶片质感":`Pour-over coffee by a window, warm morning light, film grain`,"雾里的一座山，极简海报构图":`A mountain in fog, minimalist poster composition`,"一只戴着宇航头盔的柴犬，3D 卡通风格":`A Shiba Inu wearing a space helmet, 3D cartoon style`,"海边日落延时，镜头缓慢推进":`Sunset by the sea, timelapse with a slow push-in`,"雨夜的城市街角，霓虹倒影":`A city corner on a rainy night, neon reflections`,咖啡液滴落入杯中的慢动作特写:`Slow-motion close-up of a coffee drop landing in a cup`,"温暖安静的女声旁白：欢迎来到 vivat":`A warm, quiet female voiceover: welcome to vivat`,"轻快的清晨钢琴，三十秒":`Light morning piano, thirty seconds`,"把这段话润色得更简洁：":`Tighten this paragraph:`,"还没有可用于{cap}的模型":`No {cap} model configured yet`,"在设置里添加供应商，或在配置中为这个能力指定一个模型。":`Add a provider in Settings, or pick a model for this capability in the config.`,去设置:`Open Settings`,模型:`Model`,"描述你想生成的画面…":`Describe the image you want…`,"描述镜头、动作与氛围…":`Describe the shot, motion and mood…`,"输入要朗读的文字，或描述想要的音乐…":`Type the words to read aloud, or describe the music…`,"转写会读取下面的音频或视频参考；可以在更多选项里调整输出格式。":`Transcription reads the audio or video references below; output format lives under More options.`,"写下你想问或想写的内容…":`Ask something, or describe what to write…`,移除参考:`Remove reference`,"＋ 参考（{n}）":`+ Reference ({n})`,"＋ 参考":`+ Reference`,图像参考:`Image reference`,视频参考:`Video reference`,音频参考:`Audio reference`,"字幕 / 文本参考":`Subtitle / text reference`,比例:`Aspect`,画面比例:`Aspect ratio`,"{a}（再点一次清除）":`{a} (click again to clear)`,自定义:`Custom`,尺寸:`Size`,数量:`Count`,"时长（秒）":`Duration (s)`,输出格式:`Output format`,"全部（文本 + SRT）":`All (text + SRT)`,仅文本:`Text only`,"仅 SRT":`SRT only`,预估:`Estimate`,"只计算请求与费用，不调用上游":`Build the request and estimate cost without calling the provider`,"提交中…":`Submitting…`,更多选项:`More options`,系统指令:`System instructions`,质量:`Quality`,"预算上限（元）":`Budget cap (CNY)`,"超时（秒）":`Timeout (s)`,后台任务:`Background job`,生成音频:`Generate audio`,水印:`Watermark`,幂等键:`Idempotency key`,"相同键 + 相同请求会复用已有任务":`Same key + same request reuses the existing job`,"{cap} · 第一件作品":`{cap} · First piece`,"写下一句话，剩下的交给 vivat。":`Write one line. Let vivat do the rest.`,"写好后按「生成」。你可以随时回来调整参数，或从作品库里挑一个参考。":`Press Generate when ready. You can tweak settings later or pull a reference from the library.`,"需要 JSON 对象":`Needs a JSON object`,"无法读取作品：{err}":`Could not load the piece: {err}`,"正在载入作品…":`Loading…`,"打开文件（{mime}）":`Open file ({mime})`,"已加入 {n} 个参考":`Added {n} reference|Added {n} references`,已加入参考:`Added to references`,"已复制{label}":`Copied {label}`,复制失败:`Copy failed`,"资产 ID":`Asset ID`,生成中:`Generating`,失败:`Failed`,已取消:`Canceled`,文件:`File`,生成完成:`Generation complete`,"生成失败：{err}":`Generation failed: {err}`,生成失败:`Generation failed`,请求失败:`Request failed`,无法预估:`Cannot estimate`,"预估 {cost} {cur}":`Est. {cost} {cur}`,"（部分）":` (partial)`,"无法估价（{status}）":`No price ({status})`,已生成请求计划:`Request plan ready`,"正在生成…":`Generating…`,"已完成，但没有返回媒体":`Finished, but no media was returned`,"文件 {i}":`File {i}`,把这个结果加入下一轮的参考:`Use this result as a reference for the next round`,用作参考:`Use as reference`,"复制 ID":`Copy ID`,本次结果:`Results from this session`,新对话:`New chat`,未命名对话:`Untitled chat`,发送第一条消息后保存:`Saved after the first message`,删除对话:`Delete chat`,"删除这段对话？此操作不可撤销。":`Delete this chat? This cannot be undone.`,已删除对话:`Chat deleted`,已从此处开启新分支:`Forked into a new chat`,分支:`Fork`,从这条回复开始一段新对话:`Start a new chat from this reply`,与:`Shares sessions with`,共用会话:`vivat agent`,"媒体 Agent":`Media agent`,"⌘/Ctrl + Enter 发送":`⌘/Ctrl + Enter to send`,"告诉 vivat 你想做什么…":`Tell vivat what to make…`,消息:`Message`,发送:`Send`,"发送（⌘/Ctrl + Enter）":`Send (⌘/Ctrl + Enter)`,自动批准:`Auto-approve`,自动批准付费与写入类工具调用:`Approve paid and write tool calls automatically`,选项:`Options`,"选项 · 自动批准":`Options · auto-approve`,步数上限:`Max steps`,"预算（元）":`Budget (CNY)`,停止:`Stop`,已停止:`Stopped`,"正在停止…":`Stopping…`,"正在工作…":`Working…`,"等待你的许可…":`Waiting for your approval…`,需要你的许可:`Needs your approval`,付费操作:`Paid tool`,写入操作:`Write tool`,查看参数:`View arguments`,允许一次:`Allow once`,本次运行始终允许:`Always allow for this run`,拒绝:`Reject`,"备注（可选）":`Note (optional)`,备注:`Note`,"有什么想做的？":`What would you like to make?`,"把目标告诉 vivat，它会自己挑选工具、生成作品、必要时先征求你的同意。":`Describe the goal. vivat picks the tools, makes the work, and asks before anything risky.`,"生成一张 1024x1024 的极简海报：雾中的山":`Make a 1024x1024 minimalist poster: a mountain in fog`,看看我现在配置了哪些模型和供应商:`Show the models and providers I have configured`,"把作品库里最新的一张图做成 9:16 竖版视频":`Turn the newest image in the library into a 9:16 vertical video`,"完成 · {bits}":`Done · {bits}`,"活动 · {n} 个工具":`Activity · {n} tool|Activity · {n} tools`,"活动 · {n} 个工具 · {sec}":`Activity · {n} tool(s) · {sec}`,活动:`Activity`,"活动 · 有错误":`Activity · error`,"活动 · {n} 个工具 · 有错误":`Activity · {n} tool(s) · error`,"活动 · {n} 个工具 · {sec} · 有错误":`Activity · {n} tool(s) · {sec} · error`,正在工作:`Working`,"正在工作 · {n} 个工具":`Working · {n} tool|Working · {n} tools`,思考:`Thinking`,未完成:`not finished`,本轮已中断:`This turn was interrupted`,本轮被中断:`This turn was interrupted`,"{n} 件作品":`{n} piece|{n} pieces`,还没有作品:`No pieces yet`,"{n} 个任务进行中":`{n} task running|{n} tasks running`,视图:`View`,任务:`Tasks`,"任务 {n}":`Tasks {n}`,上传:`Upload`,"上传中…":`Uploading…`,全部:`All`,"搜索 模型 / 类型 / ID":`Search model / type / ID`,"搜索 名称 / 模型 / 类型 / 来源":`Search name / model / type / source`,嵌入索引:`Embedding index`,语义:`Semantic`,"按语义搜索（本地嵌入索引）":`Search by meaning (local embedding index)`,"已开始建立嵌入索引（任务 {id}）":`Embedding index build started (task {id})`,嵌入索引已更新:`Embedding index updated`,"需要本地嵌入模型：vivat embed install":`Local embedding model required: vivat embed install`,"建立或更新本地嵌入索引（不自动运行，按需开启；消耗 GPU/CPU）":`Build or update the local embedding index (never automatic; runs only when asked; uses GPU/CPU)`,"建立索引中…":`Indexing…`,"更新嵌入索引 {n}":`Update index ({n})`,建立嵌入索引:`Build embedding index`,"建立嵌入索引 {n}":`Build embedding index ({n})`,"更新嵌入索引 {n}（待 {p}）":`Update index ({n}, {p} pending)`,"更新嵌入索引 {n}（清理 {p}）":`Update index ({n}, {p} stale)`,找相似:`Find similar`,"以图搜图：在当前嵌入索引里找相似作品":`Image search: find similar works in the local embedding index`,清除以图搜图:`Clear image search`,"相似：{id} ×":`Similar: {id} ×`,"语义搜索 描述作品内容":`Semantic search: describe the piece`,"输入描述，按语义查找作品（如：红色方块 海报）":`Describe what you are looking for (e.g. red square poster)`,"正在语义搜索…":`Searching by meaning…`,"没有语义匹配的作品。":`No semantic matches.`,上一页:`Previous`,下一页:`Next`,"第 {from}-{to} 件，共 {n} 件":`Showing {from}-{to} of {n}`,搜索作品:`Search library`,这里还很安静:`It is quiet in here`,"去「生成」做第一件作品；也可以把文件拖到这里，或点右上角上传。":`Make your first piece in Generate — or drop files here, or use Upload above.`,"没有符合条件的作品。":`No pieces match this filter.`,松开以上传:`Drop to upload`,"正在上传 {name}（{size}）…":`Uploading {name} ({size})…`,"上传失败：{err}":`Upload failed: {err}`,"已上传 {n} 个文件":`Uploaded {n} file|Uploaded {n} files`,已删除:`Deleted`,"删除作品 {id}？本地文件会一并移除。":`Delete piece {id}? The local file is removed too.`,查看作品:`Open piece`,作品详情:`Piece details`,引用:` reference`,复制引用:`Copy ref`,来源:`Source`,类型:`Type`,大小:`Size`,时间:`Time`,时间线渲染:`Timeline render`,还没有任务:`No tasks yet`,"每次生成都会留下一条记录：状态、耗时与费用都在这里。":`Every generation leaves a record: status, duration and cost.`,"搜索作品 ID / 模型":`Search ID / model`,"供应商、工具、用量与本地服务。":`Providers, tools, usage and the local service.`,供应商:`Providers`,工具:`Tools`,用量:`Usage`,服务:`Service`,配置:`Config`,设置分区:`Settings sections`,"模型通过供应商（渠道）接入。密钥只保存在本机，界面不会再次显示。":`Models come through providers. Keys stay on this machine and are never shown again.`,添加供应商:`Add provider`,测试:`Test`,编辑:`Edit`,还没有供应商:`No providers yet`,"添加一个渠道并填入 API Key，就可以开始生成。也可以在终端运行 vivat init。":`Add a channel with an API key to start generating. You can also run vivat init in a terminal.`,已保存密钥:`Key stored`,"读取环境变量 {env}":`Reads env {env}`,缺少密钥:`No key`,未列出模型:`No models listed`,"编辑供应商 · {id}":`Edit provider · {id}`,名称:`Name`,"例如 ark-main":`e.g. ark-main`,协议:`Protocol`,"例如 tokendance-ark-image":`e.g. tokendance-ark-image`,"API 地址（Base URL）":`API base URL`,"https://…（留空使用协议默认地址）":`https://… (blank uses the protocol default)`,"API Key":`API key`,留空则保持不变:`Leave blank to keep`,粘贴密钥:`Paste key`,或读取环境变量:`Or read env var`,"例如 ARK_API_KEY":`e.g. ARK_API_KEY`,模型列表:`Models`,"每行或逗号分隔一个模型 ID":`One model ID per line or comma separated`,高级:`Advanced`,"Secret Key（签名鉴权）":`Secret key (signed auth)`,"保存中…":`Saving…`,"已创建 {id}":`Created {id}`,"已更新 {id}":`Updated {id}`,需要供应商名称:`Provider name is required`,需要协议:`Protocol is required`,"正在测试 {id}…":`Testing {id}…`,"{id}：连接正常":`{id}: connection OK`,"{id}：连接失败":`{id}: connection failed`,"测试失败：{err}":`Test failed: {err}`,"删除供应商 {id}？":`Remove provider {id}?`,"已删除 {id}":`Removed {id}`,"清除已保存的 API Key":`Clear stored API key`,"清除已保存的 Secret Key":`Clear stored secret key`,个可用工具:`tools available`,"已绑定 surface {s}":`surface bound: {s}`,"与 MCP / CLI 共用同一实现":`same handlers as MCP / CLI`,显示未启用的工具:`Show disabled tools`,搜索工具:`Search tools`,未启用:`disabled`,写配置:`writes config`,"没有匹配的工具。":`No matching tools.`,"选择一个工具。":`Pick a tool.`,"运行中…":`Running…`,运行:`Run`,当前服务不可调用此工具:`This tool is not callable in this daemon`,完成:`Done`,原始文本:`Raw text`,"本地任务计费记录 · 不是账单":`Local job billing records · not an invoice`,上个月:`Previous month`,下个月:`Next month`,"{cost} {cur}":`{cost} {cur}`,"任务（{ok} 成功）":`tasks ({ok} ok)`,已计价:`priced`,未计价:`unpriced`,时间窗口:`window`,"这个时间段还没有计费记录。":`No billing records in this window.`,"次 · {partial} 部分":`{n} runs · {partial} partial`,"{n} 次":`{n} run|{n} runs`,本地服务:`Local service`,版本:`Version`,数据目录:`Data directory`,配置文件:`Config file`,浏览器:`Browser`,未找到:`not found`,"供应商 / 模型":`Providers / models`,"{p} 个供应商 · {m} 个模型":`Providers {p} · models {m}`,"作品 / 任务":`Pieces / tasks`,"{a} 件作品 · {t} 个任务":`Pieces {a} · tasks {t}`,个可用:`available`,环境检查:`Health checks`,正常:`OK`,有问题:`Problems`,重新检查:`Re-check`,"检查中…":`Checking…`,"正在检查…":`Checking…`,"保存在 {path}。密钥只写不读，留空表示保持原值。":`Saved to {path}. Keys are write-only; blank keeps the current value.`,浏览器渲染:`Browser rendering`,"Chromium 路径":`Chromium path`,自动检测:`auto-detect`,通道:`Channel`,存储:`Storage`,后端:`Backend`,"本地（默认）":`Local (default)`,"OSS 提供商":`OSS provider`,"OSS 详细设置":`OSS details`,Endpoint:`Endpoint`,公开访问地址:`Public base URL`,路径前缀:`Path prefix`,对象有效期:`Object TTL`,"Access Key ID":`Access Key ID`,"Access Key Secret":`Access Key Secret`,留空保持原值:`Leave blank to keep`,"停用的工具（逗号分隔）":`Disabled tools (comma separated)`,允许工具修改配置:`Allow tools to change config`,"模型能力（理解路由）":`Model capabilities (understanding routes)`,保存配置:`Save config`,配置已保存:`Settings saved`,"当前生效的配置（已脱敏）":`Effective config (redacted)`,"模型能力：{err}":`Model capabilities: {err}`,"模型能力需要是 JSON 对象":`Model capabilities must be a JSON object`,"每个项目都有共享的素材、字体、模板与多条时间线，保存在本地项目库。":`A project shares media, fonts, templates and several timelines. Projects live in the local project store.`,刷新项目列表:`Refresh projects`,新建项目:`New project`,"项目名称，例如 我的短剧":`Project name, e.g. My Short Film`,项目名称:`Project name`,"创建中…":`Creating…`,创建:`Create`,"{n} 条时间线":`{n} timeline|{n} timelines`,"项目库：{dir}":`Project store: {dir}`,先输入项目名称:`Enter a project name first`,"已创建项目 {name}":`Created project {name}`,返回项目列表:`Back to projects`,时间线:`Timelines`,新建时间线:`New timeline`,更多:`More`,更多操作:`More actions`,导出:`Export`,"复制为…":`Duplicate as…`,重命名:`Rename`,设为默认时间线:`Set as default timeline`,删除时间线:`Delete timeline`,"时间线 id 不能为空":`Timeline id is required`,"已删除时间线 {id}":`Deleted timeline {id}`,"默认时间线已设为 {title}":`Default timeline is now {title}`,项目至少保留一条时间线:`A project keeps at least one timeline`,"删除时间线「{title}」({id}) 及其目录？":`Delete timeline "{title}" ({id}) and its folder?`,至少勾选一条时间线:`Select at least one timeline`,"正在导出 {title}（{i}/{n}）…":`Exporting {title} ({i}/{n})…`,"导出完成：{ok}/{n} 条成功":`Export finished: {ok}/{n} succeeded`,导出时间线:`Export timelines`,"勾选要导出的时间线，结果会存入作品库。":`Pick the timelines to export; results go to the library.`,全选:`Select all`,取消全选:`Clear selection`,"已选 {n} 条":`{n} selected`,容器:`Container`,预设:`Preset`,画质:`Quality`,"导出中…":`Exporting…`,"导出选中（{n}）":`Export selected ({n})`,复制时间线:`Duplicate timeline`,重命名时间线:`Rename timeline`,重命名项目:`Rename project`,"项目已重命名为 {name}":`Project renamed to {name}`,"时间线 id（小写字母、数字与连字符，创建后不可变）":`Timeline id (lowercase letters, digits, hyphens; fixed once created)`,显示名称:`Display name`,"名称（可留空，自动命名为 时间线 NN；时间线 ID 由系统生成且不可变）":`Name (optional; defaults to 时间线 NN; timeline ids are generated and never change)`,"竖版 9:16 / 第 2 集":`Vertical 9:16 / Episode 2`,项目素材:`Project bin`,当前时间线尚未加载:`The timeline is not loaded yet`,"已加入时间线：{name}":`Added to timeline: {name}`,暂无项目共享资源:`No shared project resources yet`,"媒体 media/":`Media · media/`,"把素材放进项目 media/ 目录":`Put files into the project media/ folder`,"+ 时间线":`+ Timeline`,"字体 fonts/":`Fonts · fonts/`,"项目根 fonts/ 可放共享字体":`Shared fonts go in fonts/`,"模块 templates/":`Templates · templates/`,"项目根 templates/ 可放共享 motion 模板":`Shared motion templates go in templates/`,"笔记 notes/":`Notes · notes/`,"载入中…":`Loading…`,"写入中…":`Saving…`,出错:`Error`,"撤销（Ctrl/Cmd+Z）":`Undo (Ctrl/Cmd+Z)`,"重做（Ctrl/Cmd+Shift+Z）":`Redo (Ctrl/Cmd+Shift+Z)`,撤销:`Undo`,重做:`Redo`,检查时间线:`Check the timeline`,检查:`Check`,"原始 ops、状态、快照、分镜与导出":`Raw ops, state, snapshot, storyboard and export`,高级与导出:`Advanced & export`,"字体：{msg}":`Fonts: {msg}`,"预览：{msg}":`Preview: {msg}`,时间线检查:`Timeline check`,"正在载入时间线…":`Loading timeline…`,尚未载入时间线:`No timeline loaded`,"打开一条时间线开始剪辑。":`Open a timeline to start editing.`,"高级 · 原始 ops / 状态 / 快照 / 分镜 / 导出":`Advanced · Raw ops / State / Snapshot / Storyboard / Export`,缩放:`Zoom`,让时间线适应宽度:`Fit timeline to width`,适应:`Fit`,视频轨:`Video track`,音频轨:`Audio track`,字幕轨:`Caption track`,文字轨:`Text track`,图形轨:`Graphics track`,"＋ 轨道":`+ Track`,轨道:`Tracks`,"拖动块移动 · 拖两端裁剪 · 上下拖到兼容轨 · 拖轨道头排序 · 点/拖标尺定位 · Ctrl+滚轮缩放 · Alt 取消吸附 · Esc 取消拖动":`Drag clips to move · drag edges to trim · drag across tracks · drag headers to reorder · scrub the ruler · Ctrl+wheel zoom · Alt disables snapping · Esc cancels`,"轨道已锁定（点轨道头 L 解锁）":`Track is locked (click L on the track header to unlock)`,"删除轨道 {label}（{id}）以及轨道上的全部内容？":`Delete track {label} ({id}) and everything on it?`,在播放头处分割:`Split at playhead`,入点裁到播放头:`Trim start to playhead`,出点裁到播放头:`Trim end to playhead`,复制一份:`Duplicate`,"Agent 侧栏":`Agent sidebar`,"让 Agent 帮你改这条时间线":`Ask the agent to edit this timeline`,当前没有选中对象:`Nothing selected`,"clip {id}（轨道 {track}）":`clip {id} (track {track})`,"overlay {id}（轨道 {track}）":`overlay {id} (track {track})`,"轨道 {id}":`track {id}`,"例如：把这几个片段剪成 10 秒竖版":`e.g. cut these clips into a 10s vertical edit`,带上下文:`with context`,折叠:`Collapse`,展开:`Expand`,"从作品库选择（{n}）":`Pick from library ({n})`,作品库里还没有可用的素材:`No matching pieces in the library yet`,"＋ 加入":`+ Add`,"或输入路径 / URL / asset:<id>":`Or type a path / URL / asset:<id>`,"无法载入：{err}":`Could not load: {err}`,"正在载入 {id}…":`Loading {id}…`,"（正在载入文本…）":`（loading text…）`,每行一项:`One per line`,"文本或 JSON 数组":`Text or JSON array`,"JSON 数组":`JSON array`,"这个工具不需要参数。":`This tool takes no arguments.`,"（默认）":`(default)`,"选择时间线上的 clip、overlay 或轨道查看属性；也可以直接在预览画面上点击/拖动 overlay。":`Select a clip, overlay or track on the timeline to edit its properties — or click and drag overlays directly on the preview.`," · 有错误":` · error`,"Ctrl+Enter 发送":`Ctrl+Enter to send`,"asset:<id>、本地路径或 URL":`asset:<id>, local path or URL`,"models.capabilities · 键为 <provider>://<model>，值形如 {inputs:[text,image,audio,video], maxImages}":`models.capabilities · keyed by <provider>://<model>, value like {inputs:[text,image,audio,video], maxImages}`,"{in} 输入 · {out} 输出":`{in} in · {out} out`,"{n} 个工具":`{n} tool|{n} tools`,"{n} 步":`{n} step|{n} steps`,"{n} 部分":`{n} partial`,"、":`, `,"。密钥只写不读，留空表示保持原值。":`. Keys are write-only; blank keeps the current value.`,"例如 vivat_delete":`e.g. vivat_delete`,保存在:`Saved to`,修改选中内容:`Edit selection`,先在时间线或预览里选择一个对象:`Select something on the timeline or preview first`,已中断:`Interrupted`,"当前正在写入，稍后再试":`Saving right now — try again in a moment`,"时间线 {title} rev {rev} · {sel}":`Timeline {title} rev {rev} · {sel}`,"添加一个渠道并填入 API Key，就可以开始生成。也可以在终端运行":`Add a channel with an API key to start generating. You can also run`,"等待批准…":`waiting for approval…`,"让 Agent 修改当前时间线，例如：把选中的片段裁到 3 秒，并加一行字幕":`Ask the agent to edit this timeline, e.g. trim the selected clip to 3 seconds and add a caption`,"请根据当前选中的{sel}修改：":`Please edit the selected {sel}:`,"请检查当前时间线（{path}）并告诉我有什么问题/建议：":`Check this timeline ({path}) and tell me what looks wrong or could be better:`,"需要是 JSON 对象":`Needs to be a JSON object`},ie={上滑入:`Slide in up`,上移幅度:`Rise`,下三分之一:`Lower third`,下划线强调:`Underline accent`,下滑入:`Slide in down`,主文案:`Headline`,主色:`Main color`,交叉淡化:`Crossfade`,价格爆炸贴:`Price burst sticker`,促销贴:`Promo sticker`,倒计时:`Countdown`,倾斜标题:`Slanted title`,倾斜贴纸标签:`Slanted sticker label`,关注引导:`Follow prompt`,冲击大字:`Impact text`,冷光描边:`Cool glow outline`,冷调:`Cool tone`,副文案:`Subline`,匀速:`Linear`,卡片标题:`Card title`,印章:`Stamp`,原片:`Original`,"双语字幕（主）":`Bilingual subtitle (main)`,"双语字幕（译）":`Bilingual subtitle (translated)`,变亮:`Lighten`,变暗:`Darken`,叠加:`Overlay`,右滑入:`Slide in right`,复古立体字:`Retro 3D text`,字幕:`Subtitle`,字幕条:`Subtitle bar`,宽胶囊条:`Wide pill bar`,左滑入:`Slide in left`,差值:`Difference`,引用:`Quote`,强力:`Strong`,强调色:`Emphasis color`,得意黑:`Smiley Sans`,志莽行书:`Zhi Mang Xing`,思源宋体:`Source Han Serif`,思源黑体:`Source Han Sans`,手写便签:`Handwritten note`,打字机:`Typewriter`,描边标签:`Outlined label`,播客:`Podcast`,擦除:`Wipe`,数据强调:`Data callout`,整宽标签:`Full-width label`,整条字幕栏:`Full subtitle bar`,斜角角标:`Corner tag`,旋转速度:`Spin speed`,无底字幕:`Plain subtitle`,暖阳:`Warm sun`,更纱黑体:`Sarasa Gothic`,来源标注:`Source credit`,柔光:`Soft light`,标签:`Label`,标题:`Title`,正常:`Normal`,正片叠底:`Multiply`,步骤标:`Step marker`,流金标题:`Gilded title`,淡入:`Fade in`,淡入白场:`Dip to white`,淡入黑场:`Dip to black`,清单:`Checklist`,渐变底字幕:`Gradient subtitle`,滑动:`Slide`,滤色:`Screen`,漫画爆炸字:`Comic burst text`,电影:`Cinematic`,硬阴影字幕:`Hard-shadow subtitle`,硬阴影海报字:`Hard-shadow poster text`,空心描边:`Hollow outline`,站酷小薇:`ZCOOL XiaoWei`,站酷庆科黄油体:`ZCOOL QingKe HuangYou`,站酷快乐体:`ZCOOL KuaiLe`,章节序号:`Chapter number`,章节横幅:`Chapter banner`,等宽信息条:`Equal-width info bar`,等宽标签:`Equal-width label`,综艺描边:`Variety-show outline`,缓入:`Ease in`,缓入缓出:`Ease in-out`,缓出:`Ease out`,缩放:`Zoom`,胶囊标签:`Pill label`,胶带便签:`Tape note`,花字:`Decorative text`,荧光高亮:`Highlighter`,褪色:`Faded`,角标:`Tag`,轻微:`Light`,适中:`Medium`,阿里巴巴普惠体:`Alibaba PuHuiTi`,集数标题:`Episode title`,霓虹花字:`Neon text`,霞鹜文楷:`LXGW WenKai`,马克笔划线:`Marker underline`,马善政毛笔楷书:`Ma Shan Zheng`,鲜艳:`Vivid`,黑白:`Black & white`,龙藏体:`Long Cang`},R=_.createContext({lang:`en`,setLang:()=>{},toggleLang:()=>{},t:e=>re[e]??e,p:e=>ie[e]??e});function z(){return _.useContext(R)}function ae(e){if(!e)return``;let t=new Date(e);if(isNaN(t.getTime()))return e;let n=Date.now()-t.getTime(),r=L===`zh`,i=Math.round(n/1e3);if(i<45)return r?`刚刚`:`just now`;let a=Math.round(i/60);if(a<60)return r?`${a} 分钟前`:`${a}m ago`;let o=Math.round(a/60);if(o<24)return r?`${o} 小时前`:`${o}h ago`;let s=Math.round(o/24);if(s===1)return r?`昨天`:`yesterday`;if(s<7)return r?`${s} 天前`:`${s}d ago`;let c=new Date,l=t.getFullYear()===c.getFullYear(),u=String(t.getMonth()+1).padStart(2,`0`),d=String(t.getDate()).padStart(2,`0`);return l?`${u}-${d}`:`${t.getFullYear()}-${u}-${d}`}function oe(e,t){if(!e||!t)return``;let n=new Date(e).getTime(),r=new Date(t).getTime();if(isNaN(n)||isNaN(r)||r<n)return``;let i=(r-n)/1e3;return i<60?`${i.toFixed(+(i<10))}s`:`${Math.floor(i/60)}m${Math.round(i%60)}s`}function se(e){return e?e<1e3?String(e):e<1e6?(e/1e3).toFixed(+(e<1e4))+`k`:(e/1e6).toFixed(1)+`M`:`0`}var ce={spark:N.jsx(`path`,{d:`M12 3.5l1.9 5.1 5.1 1.9-5.1 1.9L12 17.5l-1.9-5.1L5 10.5l5.1-1.9z`}),chat:N.jsx(`path`,{d:`M5 5.5h14a1 1 0 0 1 1 1v8.5a1 1 0 0 1-1 1h-7.5L7 19.5V16H5a1 1 0 0 1-1-1V6.5a1 1 0 0 1 1-1z`}),search:N.jsxs(N.Fragment,{children:[N.jsx(`circle`,{cx:`10.5`,cy:`10.5`,r:`5.5`}),N.jsx(`path`,{d:`M15 15l5 5`})]}),list:N.jsxs(N.Fragment,{children:[N.jsx(`path`,{d:`M8 6h12M8 12h12M8 18h12`}),N.jsx(`circle`,{cx:`4`,cy:`6`,r:`1`}),N.jsx(`circle`,{cx:`4`,cy:`12`,r:`1`}),N.jsx(`circle`,{cx:`4`,cy:`18`,r:`1`})]}),grid:N.jsxs(N.Fragment,{children:[N.jsx(`rect`,{x:`4`,y:`4`,width:`6.5`,height:`6.5`,rx:`1.6`}),N.jsx(`rect`,{x:`13.5`,y:`4`,width:`6.5`,height:`6.5`,rx:`1.6`}),N.jsx(`rect`,{x:`4`,y:`13.5`,width:`6.5`,height:`6.5`,rx:`1.6`}),N.jsx(`rect`,{x:`13.5`,y:`13.5`,width:`6.5`,height:`6.5`,rx:`1.6`})]}),film:N.jsxs(N.Fragment,{children:[N.jsx(`rect`,{x:`3`,y:`5`,width:`18`,height:`14`,rx:`2.2`}),N.jsx(`path`,{d:`M8 5v14M16 5v14M3 10h5M16 10h5M3 14h5M16 14h5`})]}),sliders:N.jsxs(N.Fragment,{children:[N.jsx(`path`,{d:`M4 8h8M17 8h3M4 16h3M12 16h8`}),N.jsx(`circle`,{cx:`14.5`,cy:`8`,r:`2`}),N.jsx(`circle`,{cx:`9.5`,cy:`16`,r:`2`})]}),plus:N.jsx(`path`,{d:`M12 5v14M5 12h14`}),close:N.jsx(`path`,{d:`M6 6l12 12M18 6L6 18`}),"arrow-up":N.jsx(`path`,{d:`M12 19V5M6 11l6-6 6 6`}),"arrow-left":N.jsx(`path`,{d:`M19 12H5M11 6l-6 6 6 6`}),"chevron-down":N.jsx(`path`,{d:`M6 9l6 6 6-6`}),"chevron-right":N.jsx(`path`,{d:`M9 6l6 6-6 6`}),check:N.jsx(`path`,{d:`M5 12.5l4.5 4.5L19 7.5`}),copy:N.jsxs(N.Fragment,{children:[N.jsx(`rect`,{x:`9`,y:`9`,width:`11`,height:`11`,rx:`2`}),N.jsx(`path`,{d:`M5 15V6a2 2 0 0 1 2-2h9`})]}),download:N.jsx(`path`,{d:`M12 4v11M7.5 11l4.5 4.5 4.5-4.5M5 20h14`}),trash:N.jsx(`path`,{d:`M4 7h16M9 7V4.5h6V7M6.5 7l1 12.5h9l1-12.5M10 11v5.5M14 11v5.5`}),upload:N.jsx(`path`,{d:`M12 16V5M7.5 9.5L12 5l4.5 4.5M5 20h14`}),more:N.jsxs(N.Fragment,{children:[N.jsx(`circle`,{cx:`5`,cy:`12`,r:`1.1`,fill:`currentColor`,stroke:`none`}),N.jsx(`circle`,{cx:`12`,cy:`12`,r:`1.1`,fill:`currentColor`,stroke:`none`}),N.jsx(`circle`,{cx:`19`,cy:`12`,r:`1.1`,fill:`currentColor`,stroke:`none`})]}),sun:N.jsxs(N.Fragment,{children:[N.jsx(`circle`,{cx:`12`,cy:`12`,r:`3.6`}),N.jsx(`path`,{d:`M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M5.6 18.4L7 17M17 7l1.4-1.4`})]}),moon:N.jsx(`path`,{d:`M19.5 14.5A7.5 7.5 0 0 1 9.5 4.5a7.5 7.5 0 1 0 10 10z`}),monitor:N.jsxs(N.Fragment,{children:[N.jsx(`rect`,{x:`3.5`,y:`4.5`,width:`17`,height:`12`,rx:`2`}),N.jsx(`path`,{d:`M8.5 20h7M12 16.5V20`})]}),play:N.jsx(`path`,{d:`M8 5.5v13l11-6.5z`}),stop:N.jsx(`rect`,{x:`7`,y:`7`,width:`10`,height:`10`,rx:`1.6`}),refresh:N.jsx(`path`,{d:`M20 11a8 8 0 0 0-14.2-4.4M4 5v4h4M4 13a8 8 0 0 0 14.2 4.4M20 19v-4h-4`}),external:N.jsx(`path`,{d:`M14 5h5v5M19 5l-8 8M11 6H6.5a1.5 1.5 0 0 0-1.5 1.5v10A1.5 1.5 0 0 0 6.5 19h10a1.5 1.5 0 0 0 1.5-1.5V13`}),folder:N.jsx(`path`,{d:`M3.5 7A1.5 1.5 0 0 1 5 5.5h4l2 2h8A1.5 1.5 0 0 1 20.5 9v9a1.5 1.5 0 0 1-1.5 1.5H5A1.5 1.5 0 0 1 3.5 18z`}),image:N.jsxs(N.Fragment,{children:[N.jsx(`rect`,{x:`3.5`,y:`4.5`,width:`17`,height:`15`,rx:`2.2`}),N.jsx(`circle`,{cx:`9`,cy:`10`,r:`1.6`}),N.jsx(`path`,{d:`M4 17l4.8-4.2 3.7 3.2 2.8-2.3 4.7 3.8`})]}),video:N.jsxs(N.Fragment,{children:[N.jsx(`rect`,{x:`3.5`,y:`6`,width:`12`,height:`12`,rx:`2.2`}),N.jsx(`path`,{d:`M15.5 10.5l5-3v9l-5-3z`})]}),music:N.jsx(`path`,{d:`M9 18V5.5l11-2V16M9 18a3 3 0 1 1-3-3h3M20 16a3 3 0 1 1-3-3h3`}),text:N.jsx(`path`,{d:`M5 6h14M5 12h14M5 18h9`}),edit:N.jsx(`path`,{d:`M4 20l4-.8L19 8.2l-3.2-3.2L4.8 16zM14.5 6.5l3 3`}),tool:N.jsx(`path`,{d:`M14.5 6.5a4 4 0 0 0-5.2 5L4 16.8 7.2 20l5.3-5.3a4 4 0 0 0 5-5.2l-2.6 2.6-2.8-2.8z`}),send:N.jsx(`path`,{d:`M12 19V5M6 11l6-6 6 6`}),branch:N.jsxs(N.Fragment,{children:[N.jsx(`circle`,{cx:`6`,cy:`5.5`,r:`2`}),N.jsx(`circle`,{cx:`6`,cy:`18.5`,r:`2`}),N.jsx(`circle`,{cx:`18`,cy:`8`,r:`2`}),N.jsx(`path`,{d:`M6 7.5v9M18 10c0 4-6 3-12 4.5`})]}),terminal:N.jsx(`path`,{d:`M5 7l5 5-5 5M12.5 17H19`})};function B({name:e,size:t=16,...n}){return N.jsx(`svg`,{width:t,height:t,viewBox:`0 0 24 24`,fill:`none`,stroke:`currentColor`,strokeWidth:1.6,strokeLinecap:`round`,strokeLinejoin:`round`,"aria-hidden":`true`,...n,children:ce[e]??null})}function V(e){switch(e){case`image`:return`image`;case`video`:return`video`;case`audio`:return`music`;case`text`:return`text`;default:return`folder`}}function H(e,t){let n=[],r=/(`[^`\n]+`|\*\*[^*\n]+\*\*|\*[^*\n]+\*|\[[^\]\n]+\]\([^)\s]+\))/g,i=0,a,o=0;for(;a=r.exec(e);){a.index>i&&n.push(e.slice(i,a.index));let r=a[0],s=`${t}-${o++}`;if(r.startsWith("`"))n.push(N.jsx(`code`,{children:r.slice(1,-1)},s));else if(r.startsWith(`**`))n.push(N.jsx(`strong`,{children:H(r.slice(2,-2),s)},s));else if(r.startsWith(`*`))n.push(N.jsx(`em`,{children:H(r.slice(1,-1),s)},s));else{let e=/^\[([^\]]+)\]\(([^)]+)\)$/.exec(r);if(e){let t=/^(https?:|mailto:|\/)/i.test(e[2])?e[2]:void 0;n.push(t?N.jsx(`a`,{href:t,target:`_blank`,rel:`noreferrer`,children:e[1]},s):N.jsx(_.Fragment,{children:e[1]},s))}else n.push(r)}i=a.index+r.length}return i<e.length&&n.push(e.slice(i)),n}function le(e,t){let n=[],r=e.replace(/\r\n/g,`
`).split(`
`),i=[],a=null,o=[],s=0,c=()=>{i.length&&(n.push(N.jsx(`p`,{children:H(i.join(`
`),`${t}-p-${s}`)},`${t}-p-${s++}`)),i=[])},l=()=>{if(!a)return;let e=a.items.map((e,n)=>N.jsx(`li`,{children:H(e,`${t}-li-${s}-${n}`)},n));n.push(a.ordered?N.jsx(`ol`,{children:e},`${t}-ol-${s++}`):N.jsx(`ul`,{children:e},`${t}-ul-${s++}`)),a=null},u=()=>{o.length&&(n.push(N.jsx(`blockquote`,{children:H(o.join(`
`),`${t}-q-${s}`)},`${t}-q-${s++}`)),o=[])},d=()=>{c(),l(),u()};for(let e of r){let r=e,f=/^(#{1,4})\s+(.*)$/.exec(r),p=/^\s*[-*+]\s+(.*)$/.exec(r),m=/^\s*(\d+)[.)]\s+(.*)$/.exec(r),h=/^\s*>\s?(.*)$/.exec(r);if(/^\s*$/.test(r))d();else if(f){d();let e=f[1].length,r=H(f[2],`${t}-h-${s}`),i=`${t}-h-${s++}`;e<=2||e===3?n.push(N.jsx(`h4`,{children:r},i)):n.push(N.jsx(`h5`,{children:r},i))}else p?(c(),u(),a&&a.ordered&&l(),(a||={ordered:!1,items:[]}).items.push(p[1])):m?(c(),u(),a&&!a.ordered&&l(),(a||={ordered:!0,items:[]}).items.push(m[2])):h?(c(),l(),o.push(h[1])):a&&/^\s+/.test(r)?a.items[a.items.length-1]+=`
`+r.trim():(l(),u(),i.push(r))}return d(),n}function ue({text:e}){let t=String(e??``).replace(/\r\n/g,`
`).split(/```/),n=[];return t.forEach((e,t)=>{if(t%2==1){let r=e.indexOf(`
`),i=r>=0?e.slice(r+1):e;n.push(N.jsx(`pre`,{className:`prose-code`,children:N.jsx(`code`,{children:i.replace(/\n$/,``)})},`code-${t}`))}else e.trim()&&n.push(N.jsx(_.Fragment,{children:le(e,`b${t}`)},`txt-${t}`))}),N.jsx(`div`,{className:`prose`,children:n})}var U=`#thinking`;function de(e){let t=[],n=null,r=()=>{n&&n.length&&t.push({kind:`activity`,key:`act-`+(n[0]?.id||t.length),entries:n}),n=null};for(let i of e)if(i.type===`message`&&i.role===`user`)r(),t.push({kind:`user`,entry:i});else if(i.type===`message`&&i.role===`assistant`){let e=(i.toolCalls?.length??0)>0;if(e||!(i.content||``).trim()){(e||i.reasoning)&&(n??=[]).push(i);continue}r(),t.push({kind:`prose`,entry:i})}else i.type===`tool_result`?(n??=[]).push(i):i.type===`interrupted`&&(r(),t.push({kind:`note`,entry:i}));return r(),t}function W(e){if(!e)return[];let t=e.trim();if(!t.startsWith(`{`)&&!t.startsWith(`[`))return[];try{let e=JSON.parse(t),n=[],r=e=>{e&&typeof e==`object`&&typeof e.id==`string`&&(e.mediaType||e.mime)&&n.push(e)};return Array.isArray(e.assets)&&e.assets.forEach(r),e.asset&&r(e.asset),Array.isArray(e.items)&&e.items.forEach(r),n}catch{return[]}}function G(e){return e==null?``:e<1e3?`${e}ms`:`${(e/1e3).toFixed(+(e<1e4))}s`}function fe(e){let t=[],n=[];for(let r of e)if(r.type===`message`&&r.role===`assistant`){let e=r.toolCalls||[];e.length?e.forEach((e,n)=>{t.push({key:e.id||`${r.id}-${n}`,tool:e.name,args:e.arguments,reasoning:n===0?r.reasoning:void 0,narration:n===0&&r.content||void 0})}):r.reasoning&&t.push({key:r.id,tool:U,reasoning:r.reasoning,thinking:!0,done:!0})}else if(r.type===`tool_result`){let e=[...t].reverse().find(e=>!e.done&&e.tool!==U&&(r.toolCallId&&e.key===r.toolCallId||!r.toolCallId&&e.tool===r.name))||[...t].reverse().find(e=>!e.done&&e.tool!==U);e&&(e.done=!0,e.result=r.content||``,e.err=!!r.isError,e.flag=G(r.durationMs),e.assets=W(r.content))}else r.type===`interrupted`&&n.push(r.content||``);return{rows:t,notes:n}}function pe(e){let t=[],n=[],r=``,i=``;for(let a of e)if(a.type===`assistant`)a.reasoning&&(r+=(r?`
`:``)+a.reasoning),a.text&&(i+=(i?`
`:``)+a.text);else if(a.type===`tool_call`)t.push({key:a.callId||`${a.name}-${t.length}`,tool:a.name||`tool`,args:a.arguments,reasoning:r||void 0,narration:i||void 0}),i=r=``;else if(a.type===`tool_result`){let e=[...t].reverse().find(e=>!e.done&&a.callId&&e.key===a.callId)||[...t].reverse().find(e=>!e.done);e&&(e.done=!0,e.result=a.content||``,e.err=!!a.isError,e.flag=G(a.durationMs),e.assets=W(a.content))}else(a.type===`error`||a.type===`retry`)&&a.message&&n.push(a.message);return!t.length&&(r||i)?{rows:t,notes:[...n,...i?[i]:[]]}:{rows:t,notes:n}}function me(e){if(!e)return``;let t=[];for(let[n,r]of Object.entries(e)){let e=typeof r==`string`?r:JSON.stringify(r);if(e&&e.length>46&&(e=e.slice(0,46)+`…`),t.push(`${n}: ${e}`),t.join(`, `).length>90)break}return t.join(`, `)}function K({rows:e,notes:t,live:n,open:r,onToggle:i}){let{t:a}=z(),o=e.filter(e=>!e.thinking),s=e.some(e=>e.err)||t.length>0,c=e.reduce((e,t)=>{let n=/^([\d.]+)(ms|s)$/.exec(t.flag||``);return n?e+(n[2]===`ms`?Number(n[1]):Number(n[1])*1e3):e},0),l=n?o.length?a(`正在工作 · {n} 个工具`,{n:o.length}):a(`正在工作`):`${o.length?a(`活动 · {n} 个工具`,{n:o.length}):a(`活动`)}${c>=1e3?` · ${(c/1e3).toFixed(+(c<1e4))}s`:``}${s?a(` · 有错误`):``}`;return N.jsxs(`details`,{className:`activity`,open:r,onToggle:e=>{e.currentTarget.open!==r&&i()},children:[N.jsxs(`summary`,{children:[N.jsx(`span`,{className:`act-summary-dot${n?` running`:s?` err`:``}`}),N.jsx(`span`,{children:l})]}),N.jsxs(`div`,{className:`activity-body`,children:[e.map(e=>N.jsxs(`div`,{className:`act-step`,children:[N.jsxs(`div`,{className:`act-line`,children:[N.jsx(`span`,{className:`act-tool`,children:e.thinking?a(`思考`):e.tool}),N.jsx(`span`,{className:`act-args`,children:me(e.args)}),e.err?N.jsx(`span`,{className:`act-flag err`,children:a(`失败`)}):!e.done&&!n&&!e.thinking?N.jsx(`span`,{className:`act-flag`,children:a(`未完成`)}):e.flag?N.jsx(`span`,{className:`act-flag`,children:e.flag}):null]}),e.narration&&N.jsx(`div`,{className:`act-reason`,style:{fontStyle:`normal`},children:e.narration}),e.reasoning&&N.jsx(`div`,{className:`act-reason`,children:e.reasoning}),e.result&&N.jsx(`pre`,{className:`act-out`,children:e.result.length>600?e.result.slice(0,600)+`
…`:e.result}),e.assets&&e.assets.length>0&&N.jsx(`div`,{className:`act-assets`,children:e.assets.map(e=>N.jsx(`a`,{href:E(e.id),target:`_blank`,rel:`noreferrer`,title:e.id,children:e.mediaType===`image`?N.jsx(`img`,{src:E(e.id),alt:e.id}):N.jsx(`span`,{className:`act-asset-tag`,children:e.mediaType||e.mime||`file`})},e.id))})]},e.key)),t.map((e,t)=>N.jsx(`div`,{className:`act-note`,children:e},t))]})]})}var he=[`生成一张 1024x1024 的极简海报：雾中的山`,`看看我现在配置了哪些模型和供应商`,`把作品库里最新的一张图做成 9:16 竖版视频`];function ge(){let e=ee(),{t}=z(),[n,r]=_.useState([]),[i,a]=_.useState(``),[o,s]=_.useState([]),[c,l]=_.useState(``),[u,d]=_.useState(!1),[f,p]=_.useState([]),[m,h]=_.useState(()=>{try{return localStorage.getItem(`vivat.agent`)||``}catch{return``}}),[g,v]=_.useState(`30`),[y,S]=_.useState(``),[C,w]=_.useState(!1),[T,E]=_.useState(!1),[D,O]=_.useState([]),[k,A]=_.useState(null),[j,M]=_.useState(``),[P,te]=_.useState(``),[ne,I]=_.useState(``),[L,re]=_.useState(null),[ie,R]=_.useState(``),[oe,ce]=_.useState(!1),[V,H]=_.useState(new Set),le=_.useRef(i);le.current=i;let U=_.useRef(null),W=_.useRef(null);_.useEffect(()=>{let e=U.current;e&&(e.style.height=`auto`,e.style.height=Math.min(200,Math.max(44,e.scrollHeight))+`px`)},[c]);let G=_.useCallback(()=>{x(`/api/agent/sessions`).then(e=>r(e.sessions||[])).catch(()=>{})},[]),me=_.useCallback(t=>{t?x(`/api/agent/sessions/`+encodeURIComponent(t)).then(e=>s(e.activePath||e.entries||[])).catch(t=>e(F(t),`err`)):s([])},[e]);_.useEffect(()=>{G()},[G]),_.useEffect(()=>{x(`/api/agent/agents`).then(e=>p(e.agents||[])).catch(()=>{})},[]),_.useEffect(()=>{me(i)},[i,me]),_.useEffect(()=>{W.current?.scrollIntoView({block:`end`})},[o,D,k]);let ge=e=>{a(e),O([]),A(null),M(``),re(null)},_e=()=>ge(``),ve=async(n,r)=>{if(r.stopPropagation(),confirm(t(`删除这段对话？此操作不可撤销。`)))try{await b(`/api/agent/sessions/`+encodeURIComponent(n.id),{method:`DELETE`}),e(t(`已删除对话`),`ok`),i===n.id&&_e(),G()}catch(t){e(F(t),`err`)}},ye=async(n,r)=>{try{let i=await b(`/api/agent/sessions/`+encodeURIComponent(n)+`/fork`,{method:`POST`,headers:{"content-type":`application/json`},body:JSON.stringify({entry:r})});e(t(`已从此处开启新分支`),`ok`),G(),ge(i.id)}catch(t){e(F(t),`err`)}},be=async()=>{let e=c.trim();if(e&&!T){E(!0),M(``),O([]),A(null),re(null),R(``),l(``);try{let t={prompt:e,yes:u,background:!0};i&&(t.session=i),m&&(t.agent=m),g.trim()&&(t.max_steps=Number(g)),y.trim()&&(t.max_cost=Number(y));let n=await b(`/api/agent/run`,{method:`POST`,headers:{"content-type":`application/json`},body:JSON.stringify(t)});te(n.run),I(`running`),n.session&&n.session!==le.current&&(a(n.session),G())}catch(e){M(F(e)),E(!1)}}};_.useEffect(()=>{if(!P)return;let n=!1,r,i=async()=>{try{let a=await x(`/api/agent/runs/`+encodeURIComponent(P));if(n)return;if(O(a.events||[]),I(a.status),re(a.pendingApproval||null),a.status===`done`||a.status===`error`||a.status===`canceled`){E(!1),te(``),I(``),re(null),O([]),a.result&&A({ok:!0,session:a.session,status:a.result.status,text:``,steps:a.result.steps,toolCalls:a.result.toolCalls,reportStatus:a.result.reportStatus,usage:a.result.usage}),a.error?(M(a.error),e(a.error,`err`)):a.status===`canceled`&&e(t(`已停止`),``),G(),a.session===le.current&&me(a.session);return}r=window.setTimeout(i,600)}catch(e){n||(M(F(e)),E(!1),te(``),I(``))}};return i(),()=>{n=!0,r&&window.clearTimeout(r)}},[P,G,me,e]);let xe=async t=>{if(P&&L){ce(!0);try{let e={decision:t};ie.trim()&&(e.reason=ie.trim()),await b(`/api/agent/runs/`+encodeURIComponent(P)+`/approvals/`+encodeURIComponent(L.id)+`/decision`,{method:`POST`,headers:{"content-type":`application/json`},body:JSON.stringify(e)}),re(null),R(``)}catch(t){e(F(t),`err`)}finally{ce(!1)}}},Se=async()=>{if(P)try{await b(`/api/agent/runs/`+encodeURIComponent(P)+`/cancel`,{method:`POST`,headers:{"content-type":`application/json`},body:`{}`}),e(t(`正在停止…`),``)}catch(t){e(F(t),`err`)}},Ce=_.useMemo(()=>de(o),[o]),we=_.useMemo(()=>pe(D),[D]),Te=n.find(e=>e.id===i),Ee=!!P&&(we.rows.length>0||D.length>0),et=Ce.length>0||Ee,tt=e=>{H(t=>{let n=new Set(t);return n.has(e)?n.delete(e):n.add(e),n})},nt=e=>{e.key===`Enter`&&(e.metaKey||e.ctrlKey)&&(e.preventDefault(),be())},rt=k?[t(`{n} 步`,{n:k.steps}),k.toolCalls?t(`{n} 个工具`,{n:k.toolCalls}):``,k.usage?t(`{in} 输入 · {out} 输出`,{in:se(k.usage.inputTokens),out:se(k.usage.outputTokens)}):``,k.reportStatus&&k.reportStatus!==`ok`?`report: ${k.reportStatus}`:``].filter(Boolean).join(` · `):``,it=null;return it=et?N.jsxs(`div`,{className:`agent-thread`,children:[Ce.map(e=>{if(e.kind===`user`)return N.jsxs(`div`,{className:`chat-user-wrap`,children:[N.jsx(`div`,{className:`chat-user`,children:e.entry.content}),N.jsx(`div`,{className:`chat-meta`,children:N.jsx(`span`,{children:ae(e.entry.at)})})]},e.entry.id);if(e.kind===`prose`)return N.jsxs(`div`,{className:`chat-assistant`,children:[N.jsx(ue,{text:e.entry.content||``}),N.jsxs(`div`,{className:`chat-meta`,children:[N.jsx(`span`,{children:ae(e.entry.at)}),i&&N.jsx(`button`,{type:`button`,className:`link`,onClick:()=>void ye(i,e.entry.id),title:t(`从这条回复开始一段新对话`),children:t(`分支`)})]})]},e.entry.id);if(e.kind===`activity`){let t=fe(e.entries);return N.jsx(K,{rows:t.rows,notes:t.notes,open:V.has(e.key),onToggle:()=>tt(e.key)},e.key)}return N.jsx(`div`,{className:`chat-assistant`,children:N.jsx(`div`,{className:`muted`,children:e.entry.content||t(`本轮已中断`)})},e.entry.id)}),Ee&&N.jsx(K,{rows:we.rows,notes:we.notes,live:!0,open:V.has(`live`),onToggle:()=>tt(`live`)}),k&&N.jsxs(`div`,{className:`muted`,style:{fontSize:11.5},children:[k.status===`ok`?t(`完成`):k.status,rt?` · ${rt}`:``,(k.status===`ok`&&k.toolCalls,``)]}),N.jsx(`div`,{ref:W})]}):N.jsxs(`div`,{className:`agent-empty`,children:[N.jsx(`h2`,{children:t(`有什么想做的？`)}),N.jsx(`p`,{children:t(`把目标告诉 vivat，它会自己挑选工具、生成作品、必要时先征求你的同意。`)}),N.jsx(`div`,{className:`sample-prompts`,children:he.map(e=>N.jsx(`button`,{type:`button`,onClick:()=>l(e),children:t(e)},e))})]}),N.jsxs(`div`,{className:`agent-page`,children:[N.jsxs(`aside`,{className:`agent-sessions`,children:[N.jsxs(`div`,{className:`agent-sessions-head`,children:[N.jsx(`span`,{className:`agent-sessions-title`,children:t(`对话`)}),N.jsx(`button`,{type:`button`,className:`icon-btn sm`,onClick:_e,title:t(`新对话`),"aria-label":t(`新对话`),children:N.jsx(B,{name:`plus`,size:15})})]}),N.jsxs(`div`,{className:`agent-session-list`,children:[!i&&N.jsxs(`div`,{className:`session-item active`,children:[N.jsx(`span`,{className:`s-title`,children:t(`新对话`)}),N.jsx(`span`,{className:`s-meta`,children:t(`发送第一条消息后保存`)})]}),n.map(e=>N.jsxs(`div`,{className:`session-item`+(i===e.id?` active`:``),onClick:()=>ge(e.id),role:`button`,tabIndex:0,onKeyDown:t=>t.key===`Enter`&&ge(e.id),title:e.title||e.id,children:[N.jsx(`span`,{className:`s-title`,children:e.title||t(`未命名对话`)}),N.jsxs(`span`,{className:`s-meta`,children:[ae(e.updatedAt),e.model?` · ${e.model}`:``]}),N.jsx(`button`,{type:`button`,className:`s-del`,onClick:t=>void ve(e,t),title:t(`删除对话`),"aria-label":t(`删除对话`),children:N.jsx(B,{name:`close`,size:12})})]},e.id))]}),N.jsx(`div`,{className:`agent-sessions-foot`,children:t(`与 vivat agent 共用会话`)})]}),N.jsxs(`section`,{className:`agent-main`,children:[N.jsxs(`header`,{className:`agent-head`,children:[N.jsxs(`div`,{style:{minWidth:0},children:[N.jsx(`div`,{className:`ah-title`,children:Te?.title||t(i?`对话`:`新对话`)}),N.jsxs(`div`,{className:`ah-meta`,children:[Te?.model||`vivat agent`,i&&Te?.updatedAt?` · ${ae(Te.updatedAt)}`:``]})]}),i&&N.jsxs(`button`,{type:`button`,className:`sm ghost`,onClick:_e,title:t(`新对话`),children:[N.jsx(B,{name:`plus`,size:14}),` `,t(`新对话`)]})]}),N.jsx(`div`,{className:`agent-scroll`,children:it}),N.jsxs(`div`,{className:`agent-composer-wrap`,children:[L&&N.jsxs(`div`,{className:`approval`,style:{marginBottom:12},children:[N.jsx(`span`,{className:`approval-kicker`,children:t(`需要你的许可`)}),N.jsxs(`div`,{className:`approval-title`,children:[N.jsxs(`span`,{className:`mono`,children:[L.tool,L.action?` · ${L.action}`:``]}),N.jsx(`span`,{className:`badge warn`,children:L.kind===`spend`?t(`付费操作`):t(`写入操作`)})]}),L.summary&&N.jsx(`div`,{className:`approval-summary`,children:L.summary}),N.jsxs(`details`,{children:[N.jsx(`summary`,{children:t(`查看参数`)}),N.jsx(`pre`,{className:`json`,style:{marginTop:6},children:JSON.stringify(L.args||{},null,2)})]}),N.jsxs(`div`,{className:`approval-actions`,children:[N.jsx(`button`,{type:`button`,className:`primary sm`,disabled:oe,onClick:()=>void xe(`approve`),children:t(`允许一次`)}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:oe,onClick:()=>void xe(`always`),children:t(`本次运行始终允许`)}),N.jsx(`button`,{type:`button`,className:`sm ghost danger`,disabled:oe,onClick:()=>void xe(`reject`),children:t(`拒绝`)}),N.jsx(`span`,{className:`spacer`}),N.jsx(`input`,{value:ie,onChange:e=>R(e.target.value),placeholder:t(`备注（可选）`),"aria-label":t(`备注`)})]})]}),j&&N.jsx(`div`,{className:`agent-error`,style:{padding:`0 0 8px`},children:j}),(T||ne)&&!L&&N.jsxs(`div`,{className:`agent-status`,children:[N.jsx(`span`,{className:`status-dot ${ne===`waiting_approval`?`warn`:`running`}`}),N.jsx(`span`,{children:t(ne===`waiting_approval`?`等待你的许可…`:`正在工作…`)}),T&&N.jsx(`button`,{type:`button`,className:`link`,style:{marginLeft:`auto`},onClick:()=>void Se(),children:t(`停止`)})]}),C&&N.jsxs(`div`,{className:`agent-opts`,style:{maxWidth:760,margin:`0 auto 8px`},children:[N.jsxs(`label`,{title:t(`选择 Agent 定义`),children:[t(`Agent 定义`),N.jsxs(`select`,{value:m,"aria-label":t(`Agent 定义`),onChange:e=>{let t=e.target.value;h(t);try{t?localStorage.setItem(`vivat.agent`,t):localStorage.removeItem(`vivat.agent`)}catch{}},children:[N.jsx(`option`,{value:``,children:t(`跟随会话 / 默认`)}),f.filter(e=>!e.error).map(e=>N.jsx(`option`,{value:e.id,title:e.description,children:e.name||e.id},e.id))]})]}),N.jsxs(`label`,{title:t(`自动批准付费与写入类工具调用`),children:[N.jsx(`input`,{type:`checkbox`,checked:u,onChange:e=>d(e.target.checked)}),` `,t(`自动批准`)]}),N.jsxs(`label`,{children:[t(`步数上限`),N.jsx(`input`,{type:`number`,value:g,onChange:e=>v(e.target.value)})]}),N.jsxs(`label`,{children:[t(`预算（元）`),N.jsx(`input`,{type:`text`,value:y,onChange:e=>S(e.target.value),placeholder:t(`不限`)})]})]}),N.jsxs(`div`,{className:`agent-composer`,children:[N.jsx(`textarea`,{ref:U,rows:1,value:c,onChange:e=>l(e.target.value),onKeyDown:nt,placeholder:t(`告诉 vivat 你想做什么…`),"aria-label":t(`消息`)}),N.jsxs(`div`,{className:`agent-composer-foot`,children:[N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>w(e=>!e),"aria-expanded":C,children:t(u?`选项 · 自动批准`:`选项`)}),N.jsx(`span`,{className:`hint`,children:t(`⌘/Ctrl + Enter 发送`)}),N.jsx(`span`,{className:`spacer`}),T?N.jsxs(`button`,{type:`button`,className:`sm danger`,onClick:()=>void Se(),children:[N.jsx(B,{name:`stop`,size:12}),` `,t(`停止`)]}):N.jsx(`button`,{type:`button`,className:`send-btn`,disabled:!c.trim(),onClick:()=>void be(),title:t(`发送（⌘/Ctrl + Enter）`),"aria-label":t(`发送`),children:N.jsx(B,{name:`send`,size:15})})]})]})]})]})]})}var _e={image:[`image`],video:[`video`],audio:[`audio`],srt:[`text`],text:[`text`],any:[`image`,`video`,`audio`,`text`]};function ve({label:e,values:t,onChange:n,assets:r,accept:i=`any`,hint:a}){let{t:o}=z(),[s,c]=_.useState(``),[l,u]=_.useState(``),d=_e[i]||_e.any,f=(r||[]).filter(e=>d.includes(e.mediaType)),p=(e,r)=>{let i=t.slice();r.trim()===``?i.splice(e,1):i[e]=r,n(i)},m=e=>{let r=e.trim();r&&!t.includes(r)&&n([...t,r])};return N.jsxs(`div`,{className:`field`,style:{display:`grid`,gap:4,fontSize:12,color:`var(--muted)`},children:[e&&N.jsx(`span`,{className:`lab`,children:e}),N.jsxs(`div`,{className:`ref-list`,children:[t.map((e,t)=>N.jsxs(`div`,{className:`ref-row`,children:[N.jsx(`input`,{value:e,onChange:e=>p(t,e.target.value),placeholder:o(`asset:<id>、本地路径或 URL`)}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>p(t,``),title:o(`移除`),children:`✕`})]},t)),N.jsxs(`div`,{className:`ref-row`,children:[N.jsxs(`select`,{value:l,onChange:e=>u(e.target.value),children:[N.jsx(`option`,{value:``,children:f.length?o(`从作品库选择（{n}）`,{n:f.length}):o(`作品库里还没有可用的素材`)}),f.map(e=>N.jsxs(`option`,{value:e.id,children:[e.id,` · `,e.mediaType,` · `,e.mime||``]},e.id))]}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:!l,onClick:()=>{m(`asset:`+l),u(``)},children:o(`＋ 加入`)})]}),N.jsxs(`div`,{className:`ref-row`,children:[N.jsx(`input`,{value:s,onChange:e=>c(e.target.value),placeholder:o(`或输入路径 / URL / asset:<id>`),onKeyDown:e=>{e.key===`Enter`&&(e.preventDefault(),m(s),c(``))}}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:!s.trim(),onClick:()=>{m(s),c(``)},children:o(`＋ 加入`)})]})]}),a&&N.jsx(`span`,{className:`muted`,style:{fontWeight:400},children:a})]})}var ye=[{id:`image`,label:`图像`},{id:`video`,label:`视频`},{id:`audio`,label:`音频`},{id:`transcription`,label:`转写`},{id:`text`,label:`文本`}],be={image:`图像`,video:`视频`,audio:`音频`,transcription:`转写`,text:`文本`},xe={image:[`清晨的手冲咖啡，窗边暖光，胶片质感`,`雾里的一座山，极简海报构图`,`一只戴着宇航头盔的柴犬，3D 卡通风格`],video:[`海边日落延时，镜头缓慢推进`,`雨夜的城市街角，霓虹倒影`,`咖啡液滴落入杯中的慢动作特写`],audio:[`温暖安静的女声旁白：欢迎来到 vivat`,`轻快的清晨钢琴，三十秒`],transcription:[],text:[`把这段话润色得更简洁：`]},Se=[`1:1`,`4:3`,`3:4`,`16:9`,`9:16`],Ce={image_refs:[],video_refs:[],audio_refs:[],srt_refs:[]};function we({label:e,value:t,onChange:n,placeholder:r}){let{t:i}=z(),[a,o]=_.useState(t?JSON.stringify(t,null,2):``),[s,c]=_.useState(``);return N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:e}),N.jsx(`textarea`,{rows:2,value:a,placeholder:r||`{}`,onChange:e=>{let t=e.target.value;if(o(t),!t.trim())c(``),n(void 0);else try{let e=JSON.parse(t);if(!e||typeof e!=`object`||Array.isArray(e)){c(i(`需要 JSON 对象`));return}c(``),n(e)}catch(e){c(e.message)}}}),s&&N.jsx(`span`,{className:`create-error`,children:s})]})}function Te({value:e,onChange:t}){let{t:n}=z(),r=Se.includes(e),[i,a]=_.useState(r||!e?``:e);return _.useEffect(()=>{a(e&&!Se.includes(e)?e:``)},[e]),N.jsxs(`div`,{className:`mini-field`,children:[N.jsx(`span`,{children:n(`比例`)}),N.jsxs(`div`,{className:`row nowrap gap-sm`,children:[N.jsx(`div`,{className:`aspect-chips`,role:`group`,"aria-label":n(`画面比例`),children:Se.map(r=>N.jsx(`button`,{type:`button`,className:e===r?`on`:``,onClick:()=>t(e===r?``:r),title:e===r?n(`{a}（再点一次清除）`,{a:r}):r,children:r},r))}),N.jsx(`input`,{className:`w-custom`,value:i,placeholder:n(`自定义`),onChange:e=>{let n=e.target.value.trim();a(n),t(n)}})]})]})}function Ee({item:e}){let{t}=z(),[n,r]=_.useState(e.asset??null),[i,a]=_.useState(null),[o,s]=_.useState(``);if(_.useEffect(()=>{if(e.asset){r(e.asset);return}let t=!1;return x(`/api/assets/`+encodeURIComponent(e.id)).then(e=>!t&&r(e.asset)).catch(e=>!t&&s(F(e))),()=>{t=!0}},[e.id,e.asset]),_.useEffect(()=>{if(a(null),!n||n.mediaType!==`text`)return;let e=!1;return fetch(E(n.id)).then(e=>e.text()).then(t=>!e&&a(t)).catch(()=>{}),()=>{e=!0}},[n]),o)return N.jsx(`div`,{className:`stage-placeholder`,children:t(`无法读取作品：{err}`,{err:o})});if(!n)return N.jsx(`div`,{className:`stage-placeholder`,children:t(`正在载入作品…`)});let c=E(n.id);switch(n.mediaType){case`image`:return N.jsx(`img`,{src:c,alt:n.id});case`video`:return N.jsx(`video`,{src:c,controls:!0,playsInline:!0});case`audio`:return N.jsx(`audio`,{src:c,controls:!0});case`text`:return N.jsx(`div`,{className:`stage-prose`,children:N.jsx(ue,{text:i??``})});default:return N.jsx(`div`,{className:`stage-placeholder`,children:N.jsx(`a`,{href:c,target:`_blank`,rel:`noreferrer`,children:t(`打开文件（{mime}）`,{mime:n.mime||n.mediaType})})})}}function et(e){if(e.startsWith(`asset:`)){let t=e.slice(6);return t.length>16?t.slice(0,16)+`…`:t}if(/^https?:\/\//.test(e))try{return new URL(e).hostname}catch{return e}let t=e.split(/[\\/]/);return t[t.length-1]||e}function tt({assets:e,refreshAssets:t,pendingRefs:n,consumePendingRefs:r,onGotoSettings:i}){let a=ee(),{t:o}=z(),s=e=>o(be[e]),[c,l]=_.useState(`image`),[u,d]=_.useState([]),[f,p]=_.useState(``),[m,h]=_.useState(``),[g,v]=_.useState(``),[y,b]=_.useState(Ce),[S,C]=_.useState(!1),[w,T]=_.useState(``),[A,j]=_.useState(``),[M,P]=_.useState(``),[te,ne]=_.useState(``),[I,L]=_.useState(``),[re,ie]=_.useState(!1),[R,ae]=_.useState(!1),[oe,se]=_.useState(``),[ce,V]=_.useState(``),[H,le]=_.useState(``),[U,de]=_.useState(``),[W,G]=_.useState(void 0),[fe,pe]=_.useState(void 0),[me,K]=_.useState(!0),[he,ge]=_.useState(!1),[_e,Se]=_.useState(``),[tt,nt]=_.useState(``),[rt,it]=_.useState([]),[at,ot]=_.useState(``);_.useEffect(()=>{let e=!1;return x(`/api/models?capability=`+c).then(t=>{if(e)return;let n=t.models||[];d(n),p(e=>n.some(t=>t.id===e)?e:n[0]?.id||``)}).catch(e=>a(F(e),`err`)),()=>{e=!0}},[c,a]),_.useEffect(()=>{n.length&&(b(e=>{let t={...e};for(let e of n){let n=e.accept===`video`?`video_refs`:e.accept===`audio`?`audio_refs`:e.accept===`srt`||e.accept===`text`?`srt_refs`:`image_refs`;t[n].includes(e.ref)||(t[n]=[...t[n],e.ref])}return t}),C(!0),a(o(`已加入 {n} 个参考`,{n:n.length}),`ok`),r())},[n,r,a]);let st=_.useMemo(()=>u.find(e=>e.id===f),[u,f]),ct=_.useMemo(()=>new Map(e.map(e=>[e.id,e])),[e]),lt=rt.filter(e=>e.status===`running`&&e.id.startsWith(`job_`)).map(e=>e.id).join(`,`);_.useEffect(()=>{if(!lt)return;let e=lt.split(`,`),n=!1,r=window.setInterval(async()=>{for(let r of e)try{let e=(await x(`/api/tasks/`+encodeURIComponent(r))).task;if(!e||!k.has(e.status))continue;if(n)return;let i=e.assets||[],s=await Promise.all(i.map(e=>x(`/api/assets/`+encodeURIComponent(e)).then(t=>({id:e,asset:t.asset})).catch(()=>({id:e}))));it(t=>t.map(t=>t.id===r?{...t,status:e.status===`succeeded`?`succeeded`:e.status===`canceled`?`canceled`:`failed`,assets:s,text:e.result?.text||``,error:e.status===`succeeded`?``:e.error||(e.status===`canceled`?o(`已取消`):o(`生成失败`)),finishedAt:Date.now()}:t)),e.status===`succeeded`?(a(o(`生成完成`),`ok`),t()):e.status!==`canceled`&&a(o(`生成失败：{err}`,{err:e.error||e.status}),`err`)}catch{}},1200);return()=>{n=!0,window.clearInterval(r)}},[lt,t,a,o]);let ut=e=>{if(!st)return null;let t={capability:c,provider:st.provider,model:st.model};m.trim()&&(t.prompt=m),g.trim()&&(t.instructions=g);for(let e of Object.keys(y))y[e].length&&(t[e]=y[e]);return w.trim()&&(t.aspect_ratio=w.trim()),A.trim()&&(t.resolution=A.trim()),M.trim()&&(t.quality=M.trim()),te.trim()&&(t.duration=Number(te)),I.trim()&&(t.count=Number(I)),re&&(t.generate_audio=!0),R&&(t.watermark=!0),oe&&(t.transcript_format=oe),ce.trim()&&(t.max_cost=Number(ce)),H.trim()&&(t.idempotency_key=H.trim()),U.trim()&&(t.timeout_seconds=Number(U)),W&&Object.keys(W).length&&(t.provider_options=W),fe&&Object.keys(fe).length&&(t.extra=fe),e?t.dry_run=!0:me&&(t.background=!0),t},dt=e=>e.data&&(e.data.error||e.data.message)||e.error||e.text||o(`请求失败`),ft=async()=>{let e=ut(!0);if(e){ge(!0),Se(``),nt(``);try{let t=await O(`vivat_generate`,e);if(t.isError)Se(o(`无法预估`)),nt(dt(t));else{let e=t.data?.plan?.quote||null;e&&e.cost?Se(o(`预估 {cost} {cur}`,{cost:e.cost,cur:e.currency||``})+(e.status===`partial`?o(`（部分）`):``)):Se(e?o(`无法估价（{status}）`,{status:e.status||`unpriced`}):o(`已生成请求计划`))}}catch(e){nt(F(e))}finally{ge(!1)}}},pt=(e,t)=>{it(n=>n.map(n=>n.id===e?{...n,...t}:n))},mt=async()=>{let e=ut(!1);if(!st||!e)return;ge(!0),nt(``),Se(``);let n=`local-`+Date.now(),r={id:n,prompt:m.trim(),model:st.id,cap:c,status:`running`,createdAt:Date.now()};it(e=>[r,...e].slice(0,12)),ot(n);try{let r=await O(`vivat_generate`,e);if(me){if(r.isError){pt(n,{status:`failed`,error:dt(r),finishedAt:Date.now()}),a(o(`生成失败`),`err`);return}let e=r.data?.job;if(e?.id)it(t=>t.map(t=>t.id===n?{...t,id:e.id}:t)),ot(t=>t===n?e.id:t);else{let e=r.data?.assets||[];pt(n,{status:`succeeded`,assets:e.map(e=>({id:e.id,asset:e})),text:r.data?.text||``,finishedAt:Date.now()}),t()}}else{if(r.isError){pt(n,{status:`failed`,error:dt(r),finishedAt:Date.now()}),a(o(`生成失败`),`err`);return}let e=r.data?.assets||[];pt(n,{status:`succeeded`,assets:e.map(e=>({id:e.id,asset:e})),text:r.data?.text||``,finishedAt:Date.now()}),a(o(`生成完成`),`ok`),t()}}catch(e){pt(n,{status:`failed`,error:F(e),finishedAt:Date.now()}),a(F(e),`err`)}finally{ge(!1)}},ht=(e,t)=>{b(n=>{let r=e===`video`?`video_refs`:e===`audio`?`audio_refs`:e===`srt`||e===`text`?`srt_refs`:`image_refs`;return n[r].includes(t)?n:{...n,[r]:[...n[r],t]}})},gt=(e,t)=>{b(n=>({...n,[e]:n[e].filter(e=>e!==t)}))},_t=Object.keys(y).flatMap(e=>y[e].map(t=>({field:e,ref:t}))),vt=_t.length,yt=rt.find(e=>e.id===at)||rt[0]||null,bt=yt?.assets?.[0]?.asset,xt=yt?.assets?.[0]?.id,St=e=>{let t=e.assets?.[0]?.asset;if(!t)return;let n=t.mediaType===`text`?`srt`:t.mediaType;ht(n,D(t.id)),C(!0),a(o(`已加入参考`),`ok`)},Ct=(e,t)=>{navigator.clipboard?.writeText(e).then(()=>a(o(`已复制{label}`,{label:t}),`ok`),()=>a(o(`复制失败`),`err`))};return N.jsxs(`div`,{children:[N.jsx(`div`,{className:`page-head`,children:N.jsxs(`div`,{children:[N.jsx(`h1`,{className:`page-title`,children:o(`生成`)}),N.jsx(`div`,{className:`page-sub`,children:o(`写下你想看到的画面、声音或文字。`)})]})}),N.jsxs(`div`,{className:`create-grid`,children:[N.jsxs(`div`,{className:`create-left`,children:[N.jsx(`div`,{className:`seg`,role:`tablist`,"aria-label":o(`能力`),children:ye.map(e=>N.jsx(`button`,{type:`button`,role:`tab`,"aria-selected":c===e.id,className:c===e.id?`active`:``,onClick:()=>{l(e.id),Se(``),nt(``)},children:o(e.label)},e.id))}),u.length===0?N.jsxs(`div`,{className:`panel empty`,children:[N.jsx(`div`,{className:`empty-title`,children:o(`还没有可用于{cap}的模型`,{cap:s(c)})}),N.jsx(`div`,{className:`empty-hint`,children:o(`在设置里添加供应商，或在配置中为这个能力指定一个模型。`)}),N.jsx(`button`,{type:`button`,className:`sm`,onClick:i,children:o(`去设置`)})]}):N.jsxs(N.Fragment,{children:[N.jsxs(`div`,{className:`composer-box`,children:[N.jsx(`div`,{children:N.jsx(`select`,{"aria-label":o(`模型`),value:f,onChange:e=>{p(e.target.value),Se(``)},style:{height:28,fontSize:12,background:`var(--sunken)`,borderColor:`transparent`,borderRadius:8,color:`var(--ink-2)`},children:u.map(e=>N.jsx(`option`,{value:e.id,children:e.id},e.id))})}),N.jsx(`textarea`,{className:`prompt-area`,value:m,onChange:e=>h(e.target.value),placeholder:o(c===`image`?`描述你想生成的画面…`:c===`video`?`描述镜头、动作与氛围…`:c===`audio`?`输入要朗读的文字，或描述想要的音乐…`:c===`transcription`?`转写会读取下面的音频或视频参考；可以在更多选项里调整输出格式。`:`写下你想问或想写的内容…`),rows:4}),N.jsxs(`div`,{className:`ref-strip`,children:[_t.map(({field:e,ref:t})=>{let n=t.startsWith(`asset:`)?t.slice(6):``,r=n?ct.get(n):void 0;return N.jsxs(`span`,{className:`ref-chip`,title:t,children:[r?.mediaType===`image`&&N.jsx(`img`,{src:E(r.id),alt:``}),N.jsx(`span`,{children:et(t)}),N.jsx(`button`,{type:`button`,onClick:()=>gt(e,t),"aria-label":o(`移除参考`),children:N.jsx(B,{name:`close`,size:12})})]},e+t)}),N.jsx(`button`,{type:`button`,className:`ref-add`,onClick:()=>C(e=>!e),children:vt?o(`＋ 参考（{n}）`,{n:vt}):o(`＋ 参考`)})]}),S&&N.jsxs(`div`,{className:`refs-panel`,children:[N.jsxs(`div`,{className:`ref-block`,children:[N.jsx(`span`,{className:`ref-block-title`,children:o(`图像参考`)}),N.jsx(ve,{values:y.image_refs,onChange:e=>b({...y,image_refs:e}),assets:e,accept:`image`})]}),N.jsxs(`div`,{className:`ref-block`,children:[N.jsx(`span`,{className:`ref-block-title`,children:o(`视频参考`)}),N.jsx(ve,{values:y.video_refs,onChange:e=>b({...y,video_refs:e}),assets:e,accept:`video`})]}),N.jsxs(`div`,{className:`ref-block`,children:[N.jsx(`span`,{className:`ref-block-title`,children:o(`音频参考`)}),N.jsx(ve,{values:y.audio_refs,onChange:e=>b({...y,audio_refs:e}),assets:e,accept:`audio`})]}),N.jsxs(`div`,{className:`ref-block`,children:[N.jsx(`span`,{className:`ref-block-title`,children:o(`字幕 / 文本参考`)}),N.jsx(ve,{values:y.srt_refs,onChange:e=>b({...y,srt_refs:e}),assets:e,accept:`srt`})]})]}),(c===`image`||c===`video`)&&N.jsxs(`div`,{className:`composer-params`,children:[N.jsx(Te,{value:w,onChange:T}),N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`尺寸`)}),N.jsx(`input`,{className:`w-mid`,value:A,onChange:e=>j(e.target.value),placeholder:c===`image`?`1024x1024`:`720p`})]}),c===`image`?N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`数量`)}),N.jsx(`input`,{className:`w-num`,type:`number`,min:1,value:I,onChange:e=>L(e.target.value),placeholder:`1`})]}):N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`时长（秒）`)}),N.jsx(`input`,{className:`w-num`,type:`number`,min:0,value:te,onChange:e=>ne(e.target.value),placeholder:`5`})]})]}),c===`transcription`&&N.jsx(`div`,{className:`composer-params`,children:N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`输出格式`)}),N.jsxs(`select`,{value:oe,onChange:e=>se(e.target.value),children:[N.jsx(`option`,{value:``,children:o(`全部（文本 + SRT）`)}),N.jsx(`option`,{value:`text`,children:o(`仅文本`)}),N.jsx(`option`,{value:`srt`,children:o(`仅 SRT`)})]})]})}),N.jsxs(`div`,{className:`composer-foot`,children:[N.jsx(`button`,{type:`button`,className:`link`,onClick:ft,disabled:he||!st,title:o(`只计算请求与费用，不调用上游`),children:o(`预估`)}),_e&&N.jsx(`span`,{className:`quote`,children:_e}),N.jsx(`span`,{className:`spacer`}),N.jsx(`button`,{type:`button`,className:`primary`,disabled:he||!st,onClick:mt,children:o(he?`提交中…`:`生成`)})]})]}),tt&&N.jsx(`div`,{className:`create-error`,children:tt}),N.jsxs(`details`,{className:`panel`,style:{padding:`12px 14px`},children:[N.jsx(`summary`,{children:o(`更多选项`)}),N.jsxs(`div`,{className:`adv`,style:{marginTop:10},children:[c===`text`&&N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:o(`系统指令`)}),N.jsx(`textarea`,{rows:2,value:g,onChange:e=>v(e.target.value),placeholder:o(`可选`)})]}),N.jsxs(`div`,{className:`adv-grid`,children:[(c===`image`||c===`video`)&&N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`质量`)}),N.jsx(`input`,{value:M,onChange:e=>P(e.target.value),placeholder:`standard / high`})]}),N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`预算上限（元）`)}),N.jsx(`input`,{value:ce,onChange:e=>V(e.target.value),placeholder:o(`不限`)})]}),N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`超时（秒）`)}),N.jsx(`input`,{type:`number`,value:U,onChange:e=>de(e.target.value),placeholder:o(`默认`)})]})]}),N.jsxs(`div`,{className:`row gap-sm`,style:{gap:14},children:[N.jsxs(`label`,{className:`row gap-sm`,children:[N.jsx(`input`,{type:`checkbox`,checked:me,onChange:e=>K(e.target.checked)}),` `,o(`后台任务`)]}),c===`video`&&N.jsxs(`label`,{className:`row gap-sm`,children:[N.jsx(`input`,{type:`checkbox`,checked:re,onChange:e=>ie(e.target.checked)}),` `,o(`生成音频`)]}),(c===`image`||c===`video`)&&N.jsxs(`label`,{className:`row gap-sm`,children:[N.jsx(`input`,{type:`checkbox`,checked:R,onChange:e=>ae(e.target.checked)}),` `,o(`水印`)]})]}),N.jsx(we,{label:`provider_options`,value:W,onChange:G}),N.jsx(we,{label:`extra`,value:fe,onChange:pe}),N.jsxs(`label`,{className:`mini-field`,children:[N.jsx(`span`,{children:o(`幂等键`)}),N.jsx(`input`,{value:H,onChange:e=>le(e.target.value),placeholder:o(`相同键 + 相同请求会复用已有任务`)})]})]})]})]})]}),N.jsx(`div`,{className:`stage`,children:yt?N.jsxs(N.Fragment,{children:[N.jsx(`div`,{className:`stage-frame`,children:yt.status===`running`?N.jsxs(`div`,{className:`stage-running`,children:[N.jsx(`div`,{className:`bar`,children:N.jsx(`i`,{})}),N.jsx(`span`,{children:o(`正在生成…`)})]}):yt.status===`failed`||yt.status===`canceled`?N.jsxs(`div`,{className:`stage-failed`,children:[yt.status===`canceled`?o(`已取消`):o(`生成失败`),yt.error?`：${yt.error}`:``]}):yt.assets&&yt.assets.length>0?N.jsx(Ee,{item:yt.assets[0]}):yt.text?N.jsx(`div`,{className:`stage-prose`,children:N.jsx(ue,{text:yt.text})}):N.jsx(`div`,{className:`stage-placeholder`,children:o(`已完成，但没有返回媒体`)})}),N.jsxs(`div`,{className:`stage-meta`,children:[N.jsxs(`div`,{className:`grow`,children:[yt.prompt&&N.jsx(`div`,{className:`stage-prompt`,children:yt.prompt}),N.jsx(`div`,{className:`stage-info`,children:(e=>{var t;if(e.status===`running`)return o(`生成中`);if(e.status===`failed`)return o(`失败`);if(e.status===`canceled`)return o(`已取消`);let n=[];e.model&&n.push(e.model);let r=e.assets?.[0]?.asset;if(r&&(n.push(o(r.mediaType===`image`?`图像`:r.mediaType===`video`?`视频`:r.mediaType===`audio`?`音频`:`文件`)),n.push((t=r.size)?t<1024?t+` B`:t<1048576?(t/1024).toFixed(0)+` KB`:(t/1048576).toFixed(1)+` MB`:``)),e.finishedAt&&e.createdAt){let t=(e.finishedAt-e.createdAt)/1e3;t>=.5&&n.push(`${t.toFixed(+(t<10))}s`)}return n.join(` · `)})(yt)}),yt.status===`succeeded`&&(yt.assets?.length||0)>1&&N.jsx(`div`,{className:`row gap-sm`,style:{marginTop:6},children:yt.assets.map((e,t)=>N.jsx(`a`,{className:`btn sm ghost`,href:E(e.id),target:`_blank`,rel:`noreferrer`,children:o(`文件 {i}`,{i:t+1})},e.id))})]}),yt.status===`succeeded`&&N.jsxs(`div`,{className:`stage-actions`,children:[bt&&N.jsx(`button`,{type:`button`,className:`sm`,onClick:()=>St(yt),title:o(`把这个结果加入下一轮的参考`),children:o(`用作参考`)}),xt&&N.jsxs(`a`,{className:`btn sm`,href:E(xt),target:`_blank`,rel:`noreferrer`,children:[N.jsx(B,{name:`external`,size:13}),` `,o(`打开`)]}),xt&&N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>Ct(xt,` ${o(`资产 ID`)}`),title:xt,children:o(`复制 ID`)})]})]}),rt.length>1&&N.jsx(`div`,{className:`filmstrip`,"aria-label":o(`本次结果`),children:rt.map(e=>{let t=e.assets?.[0]?.asset,n=e.assets?.[0]?.id;return N.jsxs(`button`,{type:`button`,className:yt&&yt.id===e.id?`active`:``,onClick:()=>ot(e.id),title:e.prompt||e.id,children:[t?.mediaType===`image`&&N.jsx(`img`,{src:E(t.id),alt:``}),t?.mediaType===`video`&&N.jsx(`video`,{src:E(t.id),muted:!0,playsInline:!0,preload:`metadata`}),!t&&n&&N.jsx(`span`,{className:`fs-icon`,children:N.jsx(B,{name:`image`,size:18})}),!t&&!n&&N.jsx(`span`,{className:`fs-icon`,children:N.jsx(B,{name:e.status===`running`?`spark`:e.status===`failed`?`close`:`text`,size:18})})]},e.id)})})]}):N.jsxs(`div`,{className:`stage-empty`,children:[N.jsx(`div`,{className:`kicker`,children:o(`{cap} · 第一件作品`,{cap:s(c)})}),N.jsx(`h2`,{children:o(`写下一句话，剩下的交给 vivat。`)}),N.jsx(`p`,{children:o(`写好后按「生成」。你可以随时回来调整参数，或从作品库里挑一个参考。`)}),(xe[c]||[]).length>0&&N.jsx(`div`,{className:`sample-prompts`,children:xe[c].map(e=>N.jsx(`button`,{type:`button`,onClick:()=>h(e),children:o(e)},e))})]})})]})]})}function nt({asset:e,id:t,startAt:n}){let{t:r}=z(),[i,a]=_.useState(e??null),[o,s]=_.useState(null),[c,l]=_.useState(``),u=_.useRef(null);if(_.useEffect(()=>{if(e){a(e);return}if(!t){a(null);return}let n=!1;return x(`/api/assets/`+encodeURIComponent(t)).then(e=>{n||a(e.asset)}).catch(e=>{n||l(String(e?.message||e))}),()=>{n=!0}},[e,t]),_.useEffect(()=>{if(s(null),!i||i.mediaType!==`text`)return;let e=!1;return fetch(E(i.id)).then(e=>e.text()).then(t=>{e||s(t)}).catch(()=>{}),()=>{e=!0}},[i]),_.useEffect(()=>{if(!i||i.mediaType!==`video`||typeof n!=`number`||n<=0)return;let e=u.current;if(!e)return;let t=()=>{try{e.currentTime=n}catch{}};return e.readyState>=1?t():e.addEventListener(`loadedmetadata`,t,{once:!0}),()=>e.removeEventListener(`loadedmetadata`,t)},[i,n]),c)return N.jsx(`div`,{className:`media-stage`,children:N.jsx(`div`,{className:`placeholder`,children:r(`无法载入：{err}`,{err:c})})});if(!i)return N.jsx(`div`,{className:`media-stage`,children:N.jsx(`div`,{className:`placeholder`,children:r(`正在载入 {id}…`,{id:t||r(`作品`)})})});let d=E(i.id);switch(i.mediaType){case`image`:return N.jsx(`div`,{className:`media-stage`,children:N.jsx(`img`,{src:d,alt:i.id})});case`video`:return N.jsx(`div`,{className:`media-stage`,children:N.jsx(`video`,{ref:u,src:d,controls:!0})});case`audio`:return N.jsx(`div`,{className:`media-stage`,children:N.jsx(`audio`,{src:d,controls:!0})});case`text`:return N.jsx(`pre`,{className:`text-preview`,children:o??r(`（正在载入文本…）`)});default:return N.jsx(`div`,{className:`media-stage`,children:N.jsx(`div`,{className:`placeholder`,children:i.mime||`binary`})})}}var rt=[{id:`all`,label:`全部`},{id:`image`,label:`图像`},{id:`frame`,label:`视频帧`},{id:`prompt`,label:`提示词`},{id:`text`,label:`文本`},{id:`transcript`,label:`转写`}],it=[{id:`all`,label:`全部`},{id:`image`,label:`图像`},{id:`video`,label:`视频`},{id:`audio`,label:`音频`},{id:`text`,label:`文本`},{id:`other`,label:`其他`}],at=48,ot={image:`图像`,frame:`视频帧`,prompt:`提示词`,text:`文本`,transcript:`转写`,video:`视频`,audio:`音频`},st={image:`图像`,video:`视频`,audio:`音频`,transcription:`转写`,text:`文本`,export:`导出`,index:`嵌入索引`};function ct(e,t){let n=e.source?.kind;return n===`generate`?e.source?.model||t(`生成`):n===`render`?t(`时间线渲染`):n===`upload`||n===`add`||n===`import`?t(`上传`):e.source?.name?e.source.name:st[e.mediaType]?t(st[e.mediaType]):e.mediaType||t(`文件`)}function lt(e,t){return e.billing&&e.billing.cost&&e.billing.status!==`unpriced`?`${e.billing.cost} ${e.billing.currency||``}`.trim()+(e.billing.status===`partial`?t(`（部分）`):``):e.quote&&e.quote.cost?`~${e.quote.cost} ${e.quote.currency||``}`.trim():``}function ut(e,t){switch(e){case`running`:return t(`生成中`);case`succeeded`:return t(`完成`);case`failed`:return t(`失败`);case`canceled`:return t(`已取消`);case`interrupted`:return t(`已中断`);default:return e}}function dt({asset:e}){let{t}=z(),n=E(e.id);return e.mediaType===`image`?N.jsx(`img`,{src:n,alt:``,loading:`lazy`}):e.mediaType===`video`?N.jsxs(N.Fragment,{children:[N.jsx(`video`,{src:n+`#t=0.1`,muted:!0,playsInline:!0,preload:`metadata`}),N.jsx(`span`,{className:`tile-kind`,children:t(`视频`)})]}):e.mediaType===`audio`?N.jsxs(`span`,{className:`tile-glyph`,children:[N.jsx(B,{name:`music`,size:22}),t(`音频`)]}):e.mediaType===`text`?N.jsxs(`span`,{className:`tile-glyph`,children:[N.jsx(B,{name:`text`,size:22}),t(`文本`)]}):N.jsxs(`span`,{className:`tile-glyph`,children:[N.jsx(B,{name:`folder`,size:22}),e.mime||t(`文件`)]})}function ft({id:e}){let[t,n]=_.useState(null);if(_.useEffect(()=>{let t=!1;return x(`/api/assets/`+encodeURIComponent(e)).then(e=>!t&&n(e.asset)).catch(()=>{}),()=>{t=!0}},[e]),!t)return null;let r=E(t.id);return t.mediaType===`image`?N.jsx(`img`,{src:r,alt:``}):t.mediaType===`video`?N.jsx(`video`,{src:r+`#t=0.1`,muted:!0,playsInline:!0,preload:`metadata`}):N.jsx(B,{name:V(t.mediaType),size:16})}function pt({assets:e,refreshAssets:t,onUseRef:n,view:r,onView:i}){let a=ee(),{t:o}=z(),[s,c]=_.useState(`all`),[l,u]=_.useState(``),[d,f]=_.useState(``),[p,m]=_.useState([]),[h,g]=_.useState(0),[v,y]=_.useState({}),[S,w]=_.useState(0),[T,O]=_.useState(!1),[k,j]=_.useState(!1),[M,P]=_.useState(0),[te,ne]=_.useState(null),[I,L]=_.useState(``),[re,ie]=_.useState(!1),[R,se]=_.useState(`all`),[ce,V]=_.useState(``),[H,le]=_.useState(void 0),[ue,U]=_.useState([]),[de,W]=_.useState(!1),[G,fe]=_.useState(``),[pe,me]=_.useState([]),[K,he]=_.useState(null),[ge,_e]=_.useState(!1),[ve,ye]=_.useState(``),[be,xe]=_.useState(!1),Se=_.useRef(null),Ce=_.useRef(0);_.useEffect(()=>{t(),we()},[t]);let we=_.useCallback(()=>{x(`/api/tasks`).then(e=>me(e.tasks||[])).catch(()=>{})},[]),Te=_.useCallback(()=>{x(`/api/embed/index`).then(e=>he(e)).catch(()=>{})},[]);_.useEffect(()=>{r===`works`&&Te()},[r,M,Te]);let Ee=async()=>{_e(!0);try{let e=await C(`/api/embed/index`,{});a(o(`已开始建立嵌入索引（任务 {id}）`,{id:String(e?.jobId||``)}),`ok`),we();let t=window.setInterval(()=>{x(`/api/embed/index`).then(e=>{let n=e;he(n),n?.running||(window.clearInterval(t),_e(!1),P(e=>e+1),a(o(`嵌入索引已更新`),`ok`))}).catch(()=>{})},1500)}catch(e){_e(!1),a(F(e),`err`)}},et=_.useCallback(()=>{x(`/api/tasks`).then(e=>me(e.tasks||[])).catch(()=>{})},[]);_.useEffect(()=>{if(r!==`tasks`)return;et();let e=window.setInterval(et,2500);return()=>window.clearInterval(e)},[r,et]),_.useEffect(()=>{let e=window.setTimeout(()=>f(l.trim()),220);return()=>window.clearTimeout(e)},[l]),_.useEffect(()=>{w(0)},[d,s]),_.useEffect(()=>{if(r!==`works`)return;let e=!1,t=new URLSearchParams;return d&&t.set(`q`,d),s!==`all`&&t.set(`type`,s),t.set(`limit`,String(at)),t.set(`offset`,String(S)),x(`/api/assets?`+t.toString()).then(t=>{if(e)return;let n=t.assets||[];m(n),g(typeof t.total==`number`?t.total:n.length),y(t.categories||{}),O(!!t.hasMore),j(!0)}).catch(()=>{}),()=>{e=!0}},[r,d,s,S,M]),_.useEffect(()=>{let e=!!ce&&!d;if(r!==`works`||!re||!d&&!e){U([]),fe(``),W(!1);return}let t=!1;W(!0),fe(``);let n=R&&R!==`all`?`&kind=`+encodeURIComponent(R):``;return x(e?`/api/assets/search?image=`+encodeURIComponent(ce)+`&limit=48`+n:`/api/assets/search?q=`+encodeURIComponent(d)+`&limit=48`+n).then(e=>{t||(U(e.hits||[]),W(!1))}).catch(e=>{t||(U([]),fe(F(e)),W(!1))}),()=>{t=!0}},[r,re,d,ce,R,M]),_.useEffect(()=>{I||le(void 0)},[I]),_.useEffect(()=>{if(!I){ne(null);return}if(p.some(e=>e.id===I)||e.some(e=>e.id===I))return;let t=!1;return x(`/api/assets/`+encodeURIComponent(I)).then(e=>{!t&&e.asset&&ne(e.asset)}).catch(()=>{}),()=>{t=!0}},[I,p,e]);let tt=I&&((te?.id===I?te:null)||p.find(e=>e.id===I)||e.find(e=>e.id===I))||null,pt=_.useMemo(()=>{let e={},t=0;for(let[n,r]of Object.entries(v))e[n]=(e[n]||0)+r,t+=r;return e.all=t,e},[v]),mt=k&&!d&&Object.keys(v).length===0,ht=async e=>{if(!e)return;let n=Array.from(e);if(!n.length)return;let r=0;for(let e of n){ye(o(`正在上传 {name}（{size}）…`,{name:e.name,size:A(e.size)}));try{let t=new FormData;t.append(`file`,e,e.name),await b(`/api/assets`,{method:`POST`,body:t}),r+=1}catch(e){a(o(`上传失败：{err}`,{err:F(e)}),`err`)}}ye(``),r&&(a(o(`已上传 {n} 个文件`,{n:r}),`ok`),t(),P(e=>e+1))},gt=(e,t)=>{navigator.clipboard?.writeText(e).then(()=>a(o(`已复制{label}`,{label:t}),`ok`),()=>a(o(`复制失败`),`err`))},_t=async e=>{if(confirm(o(`删除作品 {id}？本地文件会一并移除。`,{id:e.id})))try{await b(`/api/assets/`+encodeURIComponent(e.id),{method:`DELETE`}),a(o(`已删除`),`ok`),I===e.id&&L(``),t(),P(e=>e+1)}catch(e){a(F(e),`err`)}},vt=e=>{let t=e.mediaType===`text`?`srt`:e.mediaType===`image`||e.mediaType===`video`||e.mediaType===`audio`?e.mediaType:``;t&&n(t,D(e.id))},yt=pe.filter(e=>![`succeeded`,`failed`,`canceled`,`interrupted`].includes(e.status)).length;return N.jsxs(`div`,{className:`library-drop${be?` dragging`:``}`,onDragEnter:e=>{e.dataTransfer.types.includes(`Files`)&&(Ce.current+=1,xe(!0))},onDragOver:e=>e.preventDefault(),onDragLeave:()=>{Ce.current=Math.max(0,Ce.current-1),Ce.current===0&&xe(!1)},onDrop:e=>{Ce.current=0,xe(!1),e.dataTransfer.files.length&&(e.preventDefault(),ht(e.dataTransfer.files),r!==`works`&&i(`works`))},children:[N.jsxs(`div`,{className:`page-head`,children:[N.jsxs(`div`,{children:[N.jsx(`h1`,{className:`page-title`,children:o(r===`tasks`?`任务`:`作品`)}),N.jsx(`div`,{className:`page-sub`,children:r===`tasks`?pe.length?o(`{n} 条执行记录`,{n:pe.length}):o(`还没有任务`):N.jsxs(N.Fragment,{children:[k?h?o(`{n} 件作品`,{n:h}):o(`还没有作品`):e.length?o(`{n} 件作品`,{n:e.length}):o(`还没有作品`),yt?` · ${o(`{n} 个任务进行中`,{n:yt})}`:``]})})]}),N.jsxs(`div`,{className:`page-actions`,children:[N.jsxs(`div`,{className:`seg`,role:`tablist`,"aria-label":o(`视图`),children:[N.jsx(`button`,{type:`button`,role:`tab`,"aria-selected":r===`works`,className:r===`works`?`active`:``,onClick:()=>i(`works`),children:o(`作品`)}),N.jsx(`button`,{type:`button`,role:`tab`,"aria-selected":r===`tasks`,className:r===`tasks`?`active`:``,onClick:()=>i(`tasks`),children:pe.length?o(`任务 {n}`,{n:pe.length}):o(`任务`)})]}),N.jsxs(`button`,{type:`button`,onClick:()=>Se.current?.click(),disabled:!!ve,children:[N.jsx(B,{name:`upload`,size:14}),` `,o(ve?`上传中…`:`上传`)]}),N.jsx(`input`,{ref:Se,type:`file`,multiple:!0,hidden:!0,onChange:e=>{ht(e.target.files),e.currentTarget.value=``}})]})]}),r===`works`&&N.jsxs(N.Fragment,{children:[N.jsxs(`div`,{className:`library-tools`,children:[N.jsx(`div`,{className:`chips`,children:re?rt.map(e=>N.jsx(`button`,{type:`button`,className:R===e.id?`active`:``,onClick:()=>se(e.id),children:o(e.label)},e.id)):it.map(e=>N.jsxs(`button`,{type:`button`,className:s===e.id?`active`:``,onClick:()=>c(e.id),children:[o(e.label),pt[e.id]?` ${pt[e.id]}`:``]},e.id))}),N.jsx(`span`,{className:`spacer`}),N.jsxs(`div`,{className:`chips`,style:{marginRight:8},children:[N.jsx(`button`,{type:`button`,onClick:()=>void Ee(),disabled:ge||!!K?.running,title:K&&!K.available?o(`需要本地嵌入模型：vivat embed install`):o(`建立或更新本地嵌入索引（不自动运行，按需开启；消耗 GPU/CPU）`),children:ge||K?.running?o(`建立索引中…`):K?.index?.exists?(K.index.pending??0)>0?o(`更新嵌入索引 {n}（待 {p}）`,{n:K.index.records??0,p:K.index.pending??0}):(K.index.orphaned??0)>0?o(`更新嵌入索引 {n}（清理 {p}）`,{n:K.index.records??0,p:K.index.orphaned??0}):o(`更新嵌入索引 {n}`,{n:K.index.records??0}):(K?.index?.pending??0)>0?o(`建立嵌入索引 {n}`,{n:K?.index?.pending??0}):o(`建立嵌入索引`)}),N.jsx(`button`,{type:`button`,className:re?`active`:``,onClick:()=>ie(e=>{let t=!e;return t||V(``),t}),title:o(`按语义搜索（本地嵌入索引）`),children:o(`语义`)}),re&&ce&&N.jsx(`button`,{type:`button`,className:`active`,onClick:()=>V(``),title:o(`清除以图搜图`),children:o(`相似：{id} ×`,{id:ce.length>14?ce.slice(0,14)+`…`:ce})})]}),N.jsx(`input`,{className:`library-search`,value:l,onChange:e=>{u(e.target.value),ce&&V(``)},placeholder:o(re?`语义搜索 描述作品内容`:`搜索 名称 / 模型 / 类型 / 来源`),"aria-label":o(`搜索作品`)})]}),re?!d&&!ce?N.jsx(`div`,{className:`empty`,style:{minHeight:`30vh`},children:N.jsx(`div`,{className:`empty-hint`,children:o(`输入描述，按语义查找作品（如：红色方块 海报）`)})}):G?N.jsx(`div`,{className:`empty`,style:{minHeight:`30vh`},children:N.jsx(`div`,{className:`empty-hint`,children:G})}):de&&ue.length===0?N.jsx(`div`,{className:`empty`,style:{minHeight:`30vh`},children:N.jsx(`div`,{className:`empty-hint`,children:o(`正在语义搜索…`)})}):ue.length===0?N.jsx(`div`,{className:`empty`,style:{minHeight:`30vh`},children:N.jsx(`div`,{className:`empty-hint`,children:o(`没有语义匹配的作品。`)})}):N.jsx(`div`,{className:`gallery`,children:ue.map(e=>N.jsxs(`button`,{type:`button`,className:`tile`,onClick:()=>{(e.kind===`frame`||e.kind===`transcript`)&&e.assetId&&typeof e.atSec==`number`?(le(e.atSec),L(e.assetId)):(le(void 0),e.asset&&L(e.asset.id))},title:e.id,children:[N.jsx(`div`,{className:`tile-media`,children:e.kind===`frame`&&e.assetId&&typeof e.atSec==`number`?N.jsx(`img`,{src:`/api/assets/`+encodeURIComponent(e.assetId)+`/frame?at=`+e.atSec+`&max_edge=480`,alt:``,loading:`lazy`}):e.asset?N.jsx(dt,{asset:e.asset}):N.jsx(`span`,{className:`tile-glyph`,children:N.jsx(B,{name:`text`,size:22})})}),N.jsxs(`div`,{className:`tile-caption`,children:[N.jsxs(`span`,{className:`tile-name`,children:[Math.round(e.score*100),`% · `,o(ot[e.kind]||e.kind),e.keyword?` · `+o(`关键词`):``]}),N.jsxs(`span`,{className:`tile-meta`,children:[(e.text||(e.asset?ct(e.asset,o):e.id)).slice(0,80),e.atSec&&!(e.text||``).includes(`@`)?` · @${e.atSec.toFixed(1)}s`:``]})]})]},e.id))}):mt?N.jsxs(`div`,{className:`empty`,style:{minHeight:`46vh`},children:[N.jsx(B,{name:`grid`,size:26}),N.jsx(`div`,{className:`empty-title`,children:o(`这里还很安静`)}),N.jsx(`div`,{className:`empty-hint`,children:o(`去「生成」做第一件作品；也可以把文件拖到这里，或点右上角上传。`)})]}):p.length===0?N.jsx(`div`,{className:`empty`,style:{minHeight:`30vh`},children:N.jsx(`div`,{className:`empty-hint`,children:o(`没有符合条件的作品。`)})}):N.jsx(`div`,{className:`gallery`,children:p.map(e=>N.jsxs(`button`,{type:`button`,className:`tile`,onClick:()=>L(e.id),title:e.id,children:[N.jsx(`div`,{className:`tile-media`,children:N.jsx(dt,{asset:e})}),N.jsxs(`div`,{className:`tile-caption`,children:[N.jsx(`span`,{className:`tile-name`,children:ct(e,o)}),N.jsxs(`span`,{className:`tile-meta`,children:[A(e.size),` · `,ae(e.createdAt)]})]})]},e.id))}),!re&&h>0&&N.jsxs(`div`,{className:`pager`,style:{display:`flex`,alignItems:`center`,justifyContent:`center`,gap:10,marginTop:16},children:[N.jsx(`button`,{type:`button`,className:`sm`,disabled:S<=0,onClick:()=>w(Math.max(0,S-at)),children:o(`上一页`)}),N.jsx(`span`,{className:`page-sub`,children:o(`第 {from}-{to} 件，共 {n} 件`,{from:S+1,to:Math.min(S+p.length,h),n:h})}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:!T,onClick:()=>w(S+at),children:o(`下一页`)})]})]}),r===`tasks`&&N.jsx(N.Fragment,{children:pe.length===0?N.jsxs(`div`,{className:`empty`,style:{minHeight:`40vh`},children:[N.jsx(`div`,{className:`empty-title`,children:o(`还没有任务`)}),N.jsx(`div`,{className:`empty-hint`,children:o(`每次生成都会留下一条记录：状态、耗时与费用都在这里。`)})]}):N.jsx(`div`,{className:`task-list`,children:pe.map(e=>{var t;let n=lt(e,o),r=oe(e.createdAt,e.finishedAt||e.updatedAt),a=st[e.capability||``];return N.jsxs(`div`,{className:`task-row`,title:e.id,children:[N.jsx(`span`,{className:`status-dot ${(t=e.status)===`succeeded`?`ok`:t===`failed`||t===`interrupted`?`err`:t===`canceled`?``:`running`}`}),N.jsxs(`div`,{className:`task-main`,children:[N.jsxs(`div`,{className:`task-title`,children:[e.kind===`export`?o(`导出`):a?o(a):e.capability||e.kind||o(`任务`),N.jsx(`span`,{className:`mono`,children:e.kind===`export`?[e.preset,e.out].filter(Boolean).join(` · `):e.model||e.provider||``})]}),N.jsxs(`div`,{className:`task-sub${e.status===`failed`?` err`:``}`,children:[ae(e.createdAt),r?` · ${r}`:``,e.status===`running`&&typeof e.progress==`number`&&e.progress>0?` · ${Math.round(e.progress*100)}%`:``,e.stage&&e.status===`running`?` · ${e.stage}`:``,e.error?` · ${e.error}`:``]})]}),(e.assets||[]).length>0&&N.jsx(`div`,{className:`task-thumbs`,children:(e.assets||[]).slice(0,3).map(e=>N.jsx(`button`,{type:`button`,onClick:()=>{L(e),i(`works`)},title:o(`查看作品`),children:N.jsx(ft,{id:e})},e))}),N.jsxs(`div`,{className:`task-meta`,children:[N.jsx(`span`,{children:ut(e.status,o)}),n?N.jsx(`span`,{children:n}):null]})]},e.id)})})}),tt&&N.jsxs(N.Fragment,{children:[N.jsx(`div`,{className:`drawer-backdrop`,onClick:()=>L(``)}),N.jsxs(`aside`,{className:`drawer`,"aria-label":o(`作品详情`),children:[N.jsxs(`header`,{className:`drawer-head`,children:[N.jsx(`span`,{className:`drawer-kicker`,children:st[tt.mediaType]?o(st[tt.mediaType]):tt.mediaType||o(`文件`)}),N.jsx(`button`,{type:`button`,className:`icon-btn`,onClick:()=>L(``),"aria-label":o(`关闭`),children:N.jsx(B,{name:`close`,size:16})})]}),N.jsxs(`div`,{className:`drawer-body`,children:[N.jsx(nt,{asset:tt,startAt:H}),N.jsxs(`div`,{className:`drawer-actions`,children:[tt.mediaType!==`other`&&N.jsx(`button`,{type:`button`,className:`primary sm`,onClick:()=>vt(tt),children:o(`用作参考`)}),tt.mediaType===`image`&&N.jsxs(`button`,{type:`button`,className:`sm`,onClick:()=>{V(tt.id),u(``),ie(!0),L(``)},title:o(`以图搜图：在当前嵌入索引里找相似作品`),children:[N.jsx(B,{name:`search`,size:13}),` `,o(`找相似`)]}),N.jsxs(`a`,{className:`btn sm`,href:E(tt.id),target:`_blank`,rel:`noreferrer`,children:[N.jsx(B,{name:`external`,size:13}),` `,o(`打开`)]}),N.jsxs(`button`,{type:`button`,className:`sm`,onClick:()=>gt(D(tt.id),` ${o(`引用`)}`),children:[N.jsx(B,{name:`copy`,size:13}),` `,o(`复制引用`)]}),N.jsxs(`button`,{type:`button`,className:`sm danger`,onClick:()=>void _t(tt),children:[N.jsx(B,{name:`trash`,size:13}),` `,o(`删除`)]})]}),N.jsxs(`dl`,{className:`meta-list`,children:[N.jsx(`dt`,{children:o(`资产 ID`)}),N.jsxs(`dd`,{className:`mono`,style:{display:`flex`,alignItems:`center`,gap:6},children:[N.jsx(`span`,{style:{overflowWrap:`anywhere`},children:tt.id}),N.jsx(`button`,{type:`button`,className:`icon-btn sm`,onClick:()=>gt(tt.id,` ID`),title:o(`复制 ID`),children:N.jsx(B,{name:`copy`,size:12})})]}),N.jsx(`dt`,{children:o(`来源`)}),N.jsxs(`dd`,{children:[ct(tt,o),tt.source?.provider?` · ${tt.source.provider}`:``]}),N.jsx(`dt`,{children:o(`类型`)}),N.jsx(`dd`,{children:tt.mime||tt.mediaType}),N.jsx(`dt`,{children:o(`大小`)}),N.jsx(`dd`,{children:A(tt.size)}),N.jsx(`dt`,{children:o(`时间`)}),N.jsx(`dd`,{children:ae(tt.createdAt)})]})]})]})]})]})}function mt({value:e,maxHeight:t}){let n=typeof e==`string`?e:JSON.stringify(e,null,2);return N.jsx(`pre`,{className:`json`,style:t?{maxHeight:t}:void 0,children:n})}function ht(e){return/srt|subtitle/i.test(e)?`srt`:/image|img|ref\b|^media$|images/i.test(e)&&!/video|audio/i.test(e)?`image`:/video/i.test(e)?`video`:/audio/i.test(e)?`audio`:`any`}function gt(e,t){return/(image_refs|video_refs|audio_refs|srt_refs|media|images|files|paths|assets)/i.test(e)||/asset:|local path|URL/i.test(t||``)}function _t(e,t){return/(prompt|instructions|instruction|query|srt|text|content|story|script)/i.test(e)||(t||``).length>110}function vt({value:e,onChange:t,placeholder:n}){let{t:r}=z(),[i,a]=_.useState(e?JSON.stringify(e,null,2):``),[o,s]=_.useState(``);return _.useEffect(()=>{a(e?JSON.stringify(e,null,2):``),s(``)},[e]),N.jsxs(`div`,{style:{display:`grid`,gap:2},children:[N.jsx(`textarea`,{rows:2,value:i,placeholder:n||`{}`,onChange:e=>{let n=e.target.value;if(a(n),!n.trim())s(``),t(void 0);else try{let e=JSON.parse(n);if(!e||typeof e!=`object`||Array.isArray(e)){s(r(`需要是 JSON 对象`));return}s(``),t(e)}catch(e){s(e.message)}}}),o&&N.jsx(`span`,{style:{color:`var(--err)`,fontSize:11},children:o})]})}function yt({name:e,schema:t,value:n,onChange:r,assets:i}){let{t:a}=z(),o=t.description||``;if(t.enum&&t.enum.length>0)return N.jsxs(`select`,{value:n==null?``:String(n),onChange:e=>r(e.target.value===``?void 0:e.target.value),children:[N.jsx(`option`,{value:``,children:a(`默认`)}),t.enum.map(e=>N.jsx(`option`,{value:String(e),children:String(e)},String(e)))]});if(t.oneOf&&t.oneOf.length>0){let e=t.oneOf,i=e.find(e=>e.enum),s=e.find(e=>e.type===`number`||e.type===`integer`);return i&&s?N.jsx(`input`,{value:n==null?``:String(n),placeholder:i.enum.join(` | `)+` | number`,onChange:e=>{let t=e.target.value.trim();if(t===``)return r(void 0);if(s&&/^-?\d+(\.\d+)?$/.test(t))return r(Number(t));r(t)}}):N.jsx(`input`,{value:n==null?``:typeof n==`string`?n:JSON.stringify(n),placeholder:o.slice(0,90)||a(`文本或 JSON 数组`),onChange:e=>{let t=e.target.value;if(t.trim()===``)return r(void 0);r(t)}})}switch(t.type){case`boolean`:return N.jsx(`input`,{type:`checkbox`,checked:!!n,onChange:e=>r(e.target.checked?!0:void 0),style:{width:`auto`}});case`integer`:case`number`:return N.jsx(`input`,{type:`number`,value:n??``,min:t.minimum,max:t.maximum,step:t.type===`integer`?1:`any`,onChange:e=>{let t=e.target.value;if(t===``)return r(void 0);let n=Number(t);r(isNaN(n)?void 0:n)}});case`array`:{let s=t.items?.type||`string`;return s!==`string`&&s!==`any`&&s!==void 0?N.jsx(vt,{value:n,onChange:r,placeholder:a(`JSON 数组`)}):gt(e,o)?N.jsx(ve,{values:Array.isArray(n)?n:[],onChange:r,assets:i,accept:ht(e)}):N.jsx(`textarea`,{rows:2,value:Array.isArray(n)?n.join(`
`):``,placeholder:`one per line`,onChange:e=>{let t=e.target.value.split(`
`).map(e=>e.trim()).filter(Boolean);r(t.length?t:void 0)}})}case`object`:return N.jsx(vt,{value:n,onChange:r,placeholder:`{}`});default:return _t(e,o)?N.jsx(`textarea`,{rows:e===`prompt`||e===`instructions`?3:2,value:n??``,placeholder:o.slice(0,120),onChange:e=>r(e.target.value===``?void 0:e.target.value)}):N.jsx(`input`,{value:n??``,placeholder:o.slice(0,120),onChange:e=>r(e.target.value===``?void 0:e.target.value)})}}function bt({schema:e,value:t,onChange:n,assets:r}){let{t:i}=z();if(!e||!e.properties)return N.jsx(`div`,{className:`muted`,children:i(`这个工具不需要参数。`)});let a=new Set(e.required||[]),o=Object.keys(e.properties),s=(e,r)=>{let i={...t};r===void 0?delete i[e]:i[e]=r,n(i)};return N.jsx(`div`,{style:{display:`grid`,gap:10},children:o.map(n=>{let i=e.properties[n]||{},o=i.description||``,c=i.type===`array`&&gt(n,o);return N.jsxs(`label`,{className:`field`,children:[N.jsxs(`span`,{className:`lab`,children:[N.jsx(`span`,{className:`mono`,style:{color:`var(--ink)`},children:n}),a.has(n)&&N.jsx(`span`,{className:`req`,children:`*`}),N.jsx(`span`,{className:`badge`,children:i.type||(i.oneOf?`choice`:`any`)})]}),c?N.jsx(`div`,{children:N.jsx(ve,{values:Array.isArray(t[n])?t[n]:[],onChange:e=>s(n,e.length?e:void 0),assets:r,accept:ht(n)})}):N.jsx(yt,{name:n,schema:i,value:t[n],onChange:e=>s(n,e),assets:r}),o&&N.jsx(`span`,{className:`muted`,style:{fontWeight:400},children:o})]},n)})})}var xt=[{id:`providers`,label:`供应商`},{id:`local`,label:`本地模型`},{id:`tools`,label:`工具`},{id:`usage`,label:`用量`},{id:`service`,label:`服务`},{id:`config`,label:`配置`}];function St(e,t,n){if(!e.trim())return{};let r;try{r=JSON.parse(e)}catch(e){throw Error(`${t}: ${e.message}`)}if(!r||typeof r!=`object`||Array.isArray(r))throw Error(`${t}: ${n(`需要 JSON 对象`)}`);return r}var Ct={id:``,protocol:``,apiKey:``,keyEnv:``,secretKey:``,baseUrl:``,models:``,headers:``,transport:``,defaults:``,clearApiKey:!1,clearSecretKey:!1};function wt(){let e=ee(),{t}=z(),[n,r]=_.useState([]),[i,a]=_.useState([]),[o,s]=_.useState(Ct),[c,l]=_.useState(!1),[u,d]=_.useState(!1),[f,p]=_.useState(``),m=()=>{x(`/api/providers`).then(e=>r(e.providers||[])).catch(t=>e(F(t),`err`)),x(`/api/protocols`).then(e=>a(e.protocols||[])).catch(()=>{})};_.useEffect(m,[e]);let h=e=>s(t=>({...t,...e})),g=()=>{l(!1),s(Ct),p(``),d(!0)},v=e=>{l(!0),s({id:e.id,protocol:e.protocol||``,apiKey:``,keyEnv:e.keyEnv||``,secretKey:``,baseUrl:e.baseUrl||``,models:(e.models||[]).join(`
`),headers:e.headers?JSON.stringify(e.headers,null,2):``,transport:e.transport?JSON.stringify(e.transport,null,2):``,defaults:e.defaults?JSON.stringify(e.defaults,null,2):``,clearApiKey:!1,clearSecretKey:!1}),p(``),d(!0)},y=async()=>{p(t(`保存中…`));try{let n=o.id.trim();if(!n)throw Error(t(`需要供应商名称`));if(!o.protocol.trim())throw Error(t(`需要协议`));let r={id:n,protocol:o.protocol.trim(),keyEnv:o.keyEnv.trim(),baseUrl:o.baseUrl.trim(),models:o.models.split(/[\n,]+/).map(e=>e.trim()).filter(Boolean),headers:St(o.headers,`headers`,t),transport:St(o.transport,`transport`,t),defaults:St(o.defaults,`defaults`,t),clearApiKey:o.clearApiKey,clearSecretKey:o.clearSecretKey};o.apiKey.trim()&&(r.apiKey=o.apiKey.trim()),o.secretKey.trim()&&(r.secretKey=o.secretKey.trim());let i=await C(`/api/providers`,r);e(i.created?t(`已创建 {id}`,{id:i.provider.id}):t(`已更新 {id}`,{id:i.provider.id}),`ok`),d(!1),l(!1),s(Ct),p(``),m()}catch(e){p(F(e))}},b=async n=>{p(t(`正在测试 {id}…`,{id:n}));try{let r=await C(`/api/providers/`+encodeURIComponent(n)+`/test`,{}),i=(r.checks||[]).map(e=>`${e.name}=${e.status}${e.detail?`（${e.detail}）`:``}`).join(`；`),a=(r.ok?t(`{id}：连接正常`,{id:n}):t(`{id}：连接失败`,{id:n}))+(i?` · `+i:``);p(a),e(a,r.ok?`ok`:`err`)}catch(e){p(t(`测试失败：{err}`,{err:F(e)}))}},S=async n=>{if(confirm(t(`删除供应商 {id}？`,{id:n})))try{await T(`/api/providers/`+encodeURIComponent(n)),e(t(`已删除 {id}`,{id:n}),`ok`),m()}catch(t){e(F(t),`err`)}};return N.jsxs(`div`,{className:`settings-section`,children:[N.jsxs(`div`,{className:`page-actions`,style:{justifyContent:`space-between`},children:[N.jsx(`div`,{className:`muted`,children:t(`模型通过供应商（渠道）接入。密钥只保存在本机，界面不会再次显示。`)}),N.jsxs(`button`,{type:`button`,onClick:g,children:[N.jsx(B,{name:`plus`,size:14}),` `,t(`添加供应商`)]})]}),N.jsxs(`div`,{children:[n.map(e=>N.jsxs(`div`,{className:`provider-row`,children:[N.jsx(`span`,{className:`status-dot ${e.hasApiKey||e.keyEnv?`ok`:`warn`}`,title:e.hasApiKey?t(`已保存密钥`):e.keyEnv?t(`读取环境变量 {env}`,{env:e.keyEnv}):t(`缺少密钥`)}),N.jsx(`span`,{className:`provider-id`,children:e.id}),N.jsxs(`div`,{className:`provider-meta`,children:[N.jsxs(`span`,{children:[e.protocol,e.baseUrl?N.jsxs(N.Fragment,{children:[` · `,N.jsx(`span`,{className:`mono`,children:e.baseUrl})]}):null]}),N.jsx(`span`,{children:(e.models||[]).join(t(`、`))||t(`未列出模型`)})]}),N.jsxs(`div`,{className:`provider-actions`,children:[N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>void b(e.id),children:t(`测试`)}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>v(e),children:t(`编辑`)}),N.jsx(`button`,{type:`button`,className:`sm ghost danger`,onClick:()=>void S(e.id),children:t(`删除`)})]})]},e.id)),n.length===0&&N.jsxs(`div`,{className:`empty`,style:{minHeight:`30vh`},children:[N.jsx(`div`,{className:`empty-title`,children:t(`还没有供应商`)}),N.jsxs(`div`,{className:`empty-hint`,children:[t(`添加一个渠道并填入 API Key，就可以开始生成。也可以在终端运行`),` `,N.jsx(`code`,{children:`vivat init`}),`。`]})]})]}),f&&!u&&N.jsx(`div`,{className:`muted`,children:f}),u&&N.jsxs(`div`,{className:`panel`,style:{padding:18,display:`grid`,gap:14},children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsx(`h3`,{style:{fontSize:14},children:c?t(`编辑供应商 · {id}`,{id:o.id}):t(`添加供应商`)}),N.jsx(`button`,{type:`button`,className:`icon-btn sm`,onClick:()=>d(!1),"aria-label":t(`关闭`),children:N.jsx(B,{name:`close`,size:14})})]}),N.jsxs(`div`,{className:`settings-grid`,children:[N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`名称`)}),N.jsx(`input`,{value:o.id,readOnly:c,onChange:e=>h({id:e.target.value}),placeholder:t(`例如 ark-main`)})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`协议`)}),N.jsx(`input`,{list:`protocolList`,value:o.protocol,onChange:e=>h({protocol:e.target.value}),placeholder:t(`例如 tokendance-ark-image`)}),N.jsx(`datalist`,{id:`protocolList`,children:i.map(e=>N.jsx(`option`,{value:e.id,children:(e.name||``)+(e.capabilities&&e.capabilities.length?` · `+e.capabilities.join(`/`):``)},e.id))})]}),N.jsxs(`label`,{className:`field span2`,children:[N.jsx(`span`,{className:`lab`,children:t(`API 地址（Base URL）`)}),N.jsx(`input`,{value:o.baseUrl,onChange:e=>h({baseUrl:e.target.value}),placeholder:t(`https://…（留空使用协议默认地址）`)})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`API Key`}),N.jsx(`input`,{type:`password`,autoComplete:`new-password`,value:o.apiKey,onChange:e=>h({apiKey:e.target.value}),placeholder:t(c?`留空则保持不变`:`粘贴密钥`)})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`或读取环境变量`)}),N.jsx(`input`,{value:o.keyEnv,onChange:e=>h({keyEnv:e.target.value}),placeholder:t(`例如 ARK_API_KEY`)})]}),N.jsxs(`label`,{className:`field span2`,children:[N.jsx(`span`,{className:`lab`,children:t(`模型列表`)}),N.jsx(`textarea`,{rows:2,value:o.models,onChange:e=>h({models:e.target.value}),placeholder:t(`每行或逗号分隔一个模型 ID`)})]})]}),N.jsxs(`details`,{children:[N.jsx(`summary`,{children:t(`高级`)}),N.jsxs(`div`,{className:`settings-grid`,style:{marginTop:10},children:[N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`Secret Key（签名鉴权）`)}),N.jsx(`input`,{type:`password`,autoComplete:`new-password`,value:o.secretKey,onChange:e=>h({secretKey:e.target.value}),placeholder:c?t(`留空则保持不变`):``})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Headers JSON`}),N.jsx(`textarea`,{rows:2,value:o.headers,onChange:e=>h({headers:e.target.value}),placeholder:`{"X-Header":"value"}`})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Transport JSON`}),N.jsx(`textarea`,{rows:2,value:o.transport,onChange:e=>h({transport:e.target.value}),placeholder:`{"image":"inline"}`})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Defaults JSON`}),N.jsx(`textarea`,{rows:2,value:o.defaults,onChange:e=>h({defaults:e.target.value}),placeholder:`{"image":"model-id"}`})]}),N.jsxs(`label`,{className:`row gap-sm`,children:[N.jsx(`input`,{type:`checkbox`,checked:o.clearApiKey,onChange:e=>h({clearApiKey:e.target.checked})}),` `,t(`清除已保存的 API Key`)]}),N.jsxs(`label`,{className:`row gap-sm`,children:[N.jsx(`input`,{type:`checkbox`,checked:o.clearSecretKey,onChange:e=>h({clearSecretKey:e.target.checked})}),` `,t(`清除已保存的 Secret Key`)]})]})]}),N.jsxs(`div`,{className:`row`,children:[N.jsx(`button`,{type:`button`,className:`primary`,onClick:()=>void y(),children:t(`保存`)}),N.jsx(`button`,{type:`button`,onClick:()=>d(!1),children:t(`取消`)}),f&&N.jsx(`span`,{className:`muted`,children:f})]})]})]})}function Tt({assets:e,refreshAssets:t}){let n=ee(),{t:r}=z(),[i,a]=_.useState([]),[o,s]=_.useState(null),[c,l]=_.useState(``),[u,d]=_.useState({}),[f,p]=_.useState(null),[m,h]=_.useState(!1),[g,v]=_.useState(!1),[y,b]=_.useState(``);_.useEffect(()=>{x(`/api/tools`).then(e=>{s(e);let t=e.tools||[];a(t),l(e=>e&&t.some(t=>t.name===e)?e:t.find(e=>e.enabled)?.name||``)}).catch(e=>n(F(e),`err`))},[n]);let S=i.find(e=>e.name===c),C=_.useMemo(()=>{let e=y.trim().toLowerCase();return i.filter(t=>(g||t.enabled)&&(!e||t.name.toLowerCase().includes(e)||(t.title||``).toLowerCase().includes(e)))},[i,g,y]),w=async()=>{if(c){h(!0),p(null);try{let e=await O(c,u);p(e),n(e.isError?`${c} · ${r(`失败`)}`:`${c} · ${r(`完成`)}`,e.isError?`err`:`ok`),t()}catch(e){n(F(e),`err`)}finally{h(!1)}}};return N.jsxs(`div`,{className:`settings-section`,style:{maxWidth:`none`},children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsxs(`div`,{className:`muted`,children:[o?.enabled??`…`,` `,r(`个可用工具`),o?.surface?` · ${r(`已绑定 surface {s}`,{s:o.surface})}`:``,` · `,r(`与 MCP / CLI 共用同一实现`)]}),N.jsxs(`label`,{className:`row gap-sm muted`,children:[N.jsx(`input`,{type:`checkbox`,checked:g,onChange:e=>v(e.target.checked)}),` `,r(`显示未启用的工具`)]})]}),N.jsxs(`div`,{className:`tool-split`,children:[N.jsxs(`div`,{children:[N.jsx(`input`,{value:y,onChange:e=>b(e.target.value),placeholder:r(`搜索工具`),"aria-label":r(`搜索工具`),style:{marginBottom:8,height:30,fontSize:12.5}}),N.jsxs(`div`,{className:`tool-list`,children:[C.map(e=>N.jsxs(`button`,{type:`button`,className:`tool-item${c===e.name?` active`:``}${e.enabled?``:` off`}`,onClick:()=>{l(e.name),d({}),p(null)},children:[N.jsx(`span`,{className:`t-name`,children:e.title||e.name}),N.jsxs(`span`,{className:`t-meta`,children:[e.name,e.enabled?e.writesConfig?` · ${r(`写配置`)}`:``:` · ${r(`未启用`)}`]})]},e.name)),C.length===0&&N.jsx(`div`,{className:`muted`,style:{padding:8},children:r(`没有匹配的工具。`)})]})]}),N.jsx(`div`,{children:S?N.jsxs(`div`,{className:`panel`,style:{padding:18,display:`grid`,gap:12},children:[N.jsxs(`div`,{children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsx(`h3`,{style:{fontSize:14},children:S.title||S.name}),N.jsx(`span`,{className:`mono muted`,children:S.name})]}),N.jsx(`p`,{className:`muted`,style:{marginTop:6,fontSize:12,lineHeight:1.6},children:S.description}),S.gateReason&&N.jsx(`div`,{className:`muted`,style:{color:`var(--warn)`},children:S.gateReason})]}),N.jsx(bt,{schema:S.inputSchema,value:u,onChange:d,assets:e}),N.jsxs(`div`,{className:`row`,children:[N.jsx(`button`,{type:`button`,className:`primary`,disabled:m||!S.enabled,onClick:()=>void w(),children:r(m?`运行中…`:`运行`)}),N.jsx(`button`,{type:`button`,onClick:()=>{d({}),p(null)},children:r(`重置`)}),!S.enabled&&N.jsx(`span`,{className:`muted`,children:r(`当前服务不可调用此工具`)})]}),f&&N.jsxs(`div`,{style:{display:`grid`,gap:8},children:[N.jsxs(`div`,{className:`row gap-sm`,children:[N.jsx(`span`,{className:`status-dot ${f.isError?`err`:`ok`}`}),N.jsx(`span`,{className:`muted`,children:f.isError?r(`失败`):r(`完成`)})]}),f.data?.error&&N.jsx(`div`,{style:{color:`var(--err)`,fontSize:12.5},children:f.data.error}),f.data===void 0?N.jsx(`pre`,{className:`text`,children:f.text}):N.jsx(mt,{value:f.data}),f.data!==void 0&&typeof f.text==`string`&&f.text&&N.jsxs(`details`,{children:[N.jsx(`summary`,{children:r(`原始文本`)}),N.jsx(`pre`,{className:`text`,style:{marginTop:6},children:f.text})]})]})]}):N.jsx(`div`,{className:`muted`,children:r(`选择一个工具。`)})})]})]})}function Et(e,t){let[n,r]=e.split(`-`).map(Number),i=new Date(n||new Date().getFullYear(),(r||1)-1+t,1);return`${i.getFullYear()}-${String(i.getMonth()+1).padStart(2,`0`)}`}function en(){let{t:e}=z(),t=new Date,n=`${t.getFullYear()}-${String(t.getMonth()+1).padStart(2,`0`)}`,[r,i]=_.useState(n),[a,o]=_.useState(!1),[s,c]=_.useState(null);_.useEffect(()=>{x(`/api/usage`+(a?``:`?month=`+encodeURIComponent(r))).then(c).catch(()=>{})},[r,a]);let l=s?.items||[];return N.jsxs(`div`,{className:`settings-section`,children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsxs(`div`,{className:`row gap-sm`,children:[N.jsx(`button`,{type:`button`,className:`icon-btn`,onClick:()=>i(e=>Et(e,-1)),disabled:a,title:e(`上个月`),"aria-label":e(`上个月`),children:N.jsx(B,{name:`arrow-left`,size:15})}),N.jsxs(`span`,{className:`seg mini`,children:[N.jsx(`button`,{type:`button`,className:a?``:`active`,onClick:()=>o(!1),children:r}),N.jsx(`button`,{type:`button`,className:a?`active`:``,onClick:()=>o(!0),children:e(`全部`)})]}),N.jsx(`button`,{type:`button`,className:`icon-btn`,onClick:()=>i(e=>Et(e,1)),disabled:a,title:e(`下个月`),"aria-label":e(`下个月`),children:N.jsx(B,{name:`chevron-right`,size:15})})]}),N.jsx(`span`,{className:`muted`,children:e(`本地任务计费记录 · 不是账单`)})]}),s&&N.jsxs(N.Fragment,{children:[N.jsxs(`div`,{className:`usage-hero`,children:[N.jsxs(`div`,{className:`usage-total`,children:[s.totalCost,N.jsx(`small`,{children:s.currency})]}),N.jsxs(`div`,{className:`usage-side`,children:[N.jsxs(`div`,{children:[N.jsx(`b`,{children:s.jobs}),e(`任务（{ok} 成功）`,{ok:s.succeeded})]}),N.jsxs(`div`,{children:[N.jsx(`b`,{children:s.priced}),e(`已计价`)]}),N.jsxs(`div`,{children:[N.jsx(`b`,{children:s.unpriced+s.unbilled}),e(`未计价`)]}),N.jsxs(`div`,{children:[N.jsx(`b`,{children:s.window}),e(`时间窗口`)]})]})]}),l.length>0?N.jsx(`div`,{className:`usage-rows`,children:l.map(t=>N.jsxs(`div`,{className:`usage-row`,children:[N.jsx(`span`,{className:`mono`,children:t.key}),N.jsxs(`span`,{children:[N.jsxs(`span`,{className:`u-jobs`,children:[e(`{n} 次`,{n:t.jobs}),t.partial?` · ${e(`{n} 部分`,{n:t.partial})}`:``]}),N.jsxs(`span`,{className:`u-cost`,children:[t.cost,` `,s.currency]})]})]},t.key))}):N.jsx(`div`,{className:`empty`,style:{minHeight:`20vh`},children:N.jsx(`div`,{className:`empty-hint`,children:e(`这个时间段还没有计费记录。`)})})]})]})}function tn({assets:e}){let{t}=z(),[n,r]=_.useState(null),[i,a]=_.useState(null),[o,s]=_.useState(!1),c=()=>{s(!0),x(`/api/status`).then(r).catch(()=>{}).finally(()=>s(!1)),x(`/api/doctor`).then(a).catch(()=>{})};_.useEffect(c,[]);let l=i?.checks||[];return N.jsxs(`div`,{className:`settings-section`,children:[N.jsxs(`div`,{className:`settings-block`,children:[N.jsx(`h3`,{children:t(`本地服务`)}),N.jsxs(`dl`,{className:`service-list`,children:[N.jsx(`dt`,{children:t(`版本`)}),N.jsx(`dd`,{children:n?.version||`—`}),N.jsx(`dt`,{children:t(`数据目录`)}),N.jsx(`dd`,{className:`mono`,children:n?.home||`—`}),N.jsx(`dt`,{children:t(`配置文件`)}),N.jsx(`dd`,{className:`mono`,children:n?.configPath||`—`}),N.jsx(`dt`,{children:t(`浏览器`)}),N.jsx(`dd`,{className:`mono`,style:{fontSize:11.5},children:n?.browser||t(`未找到`)}),N.jsx(`dt`,{children:t(`供应商 / 模型`)}),N.jsx(`dd`,{children:n?t(`{p} 个供应商 · {m} 个模型`,{p:n.providers,m:n.models}):`—`}),N.jsx(`dt`,{children:t(`作品 / 任务`)}),N.jsx(`dd`,{children:t(`{a} 件作品 · {t} 个任务`,{a:e.length,t:n?.tasks??`—`})}),N.jsx(`dt`,{children:t(`工具`)}),N.jsxs(`dd`,{children:[n?.mcpTools??`—`,` `,t(`个可用`)]})]})]}),N.jsxs(`div`,{className:`settings-block`,children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`,marginBottom:8},children:[N.jsxs(`h3`,{style:{margin:0},children:[t(`环境检查`),` `,i&&(i.ok?N.jsx(`span`,{className:`badge ok`,children:t(`正常`)}):N.jsx(`span`,{className:`badge err`,children:t(`有问题`)}))]}),N.jsxs(`button`,{type:`button`,className:`sm ghost`,onClick:c,disabled:o,children:[N.jsx(B,{name:`refresh`,size:13}),` `,t(o?`检查中…`:`重新检查`)]})]}),l.map((e,n)=>N.jsxs(`div`,{className:`check-row`,children:[N.jsx(`span`,{className:`status-dot ${e.status===`ok`?`ok`:e.status===`fail`?`err`:`warn`}`,style:{marginTop:5}}),N.jsx(`span`,{className:`c-name`,children:e.name}),N.jsx(`span`,{className:`c-detail`,children:e.detail||(e.status===`ok`?t(`正常`):``)})]},n)),l.length===0&&N.jsx(`div`,{className:`muted`,children:t(`正在检查…`)})]})]})}function nn(){let e=ee(),{t}=z(),[n,r]=_.useState(null),[i,a]=_.useState(``),[o,s]=_.useState(``),[c,l]=_.useState({}),u=()=>{x(`/api/config`).then(e=>{a(e.path||``),r(e.config||{});let t=e.config||{},n=t.browser||{},i=t.storage||{},o=i.oss||{},s=t.tools||{};l({browserPath:n.path||``,browserChannel:n.channel||``,storageBackend:i.backend||``,ossProvider:o.provider||``,ossBucket:o.bucket||``,ossRegion:o.region||``,ossEndpoint:o.endpoint||``,ossPublicBaseUrl:o.publicBaseUrl||``,ossPathPrefix:o.pathPrefix||``,ossObjectTtl:o.objectTtl||``,ossAccessKeyId:``,ossAccessKeySecret:``,toolsAllowConfig:!!s.allowConfig,toolsDisabled:(s.disabled||[]).join(`, `),modelsCapabilities:JSON.stringify((t.models||{}).capabilities||{},null,2)})}).catch(t=>e(F(t),`err`))};_.useEffect(u,[e]);let d=e=>l(t=>({...t,...e})),f=async()=>{s(t(`保存中…`));try{let r=e=>e.split(/[\n,]+/).map(e=>e.trim()).filter(Boolean),i={provider:c.ossProvider.trim(),bucket:c.ossBucket.trim(),region:c.ossRegion.trim(),endpoint:c.ossEndpoint.trim(),publicBaseUrl:c.ossPublicBaseUrl.trim(),pathPrefix:c.ossPathPrefix.trim(),objectTtl:c.ossObjectTtl.trim(),accessKeyId:c.ossAccessKeyId.trim(),accessKeySecret:c.ossAccessKeySecret.trim()},a=(c.modelsCapabilities||``).trim(),o={};if(a&&a!==`{}`){try{o=JSON.parse(a)}catch(e){throw Error(t(`模型能力：{err}`,{err:e.message}))}if(!o||typeof o!=`object`||Array.isArray(o))throw Error(t(`模型能力需要是 JSON 对象`))}await w(`/api/config`,{browser:{path:c.browserPath.trim(),channel:c.browserChannel.trim()},storage:{backend:c.storageBackend,oss:i},tools:{allowConfig:!!c.toolsAllowConfig,disabled:r(c.toolsDisabled||``)},models:Object.assign({},n&&n.models||{},{capabilities:o})}),s(``),e(t(`配置已保存`),`ok`),u()}catch(t){s(F(t)),e(F(t),`err`)}};return N.jsxs(`div`,{className:`settings-section`,children:[N.jsxs(`div`,{className:`muted`,children:[t(`保存在`),` `,N.jsx(`code`,{className:`mono`,children:i||`…`}),t(`。密钥只写不读，留空表示保持原值。`)]}),N.jsxs(`div`,{className:`settings-block`,children:[N.jsx(`h3`,{children:t(`浏览器渲染`)}),N.jsxs(`div`,{className:`settings-grid`,children:[N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`Chromium 路径`)}),N.jsx(`input`,{value:c.browserPath||``,onChange:e=>d({browserPath:e.target.value}),placeholder:t(`自动检测`)})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`通道`)}),N.jsx(`input`,{value:c.browserChannel||``,onChange:e=>d({browserChannel:e.target.value}),placeholder:`stable / beta / dev`})]})]})]}),N.jsxs(`div`,{className:`settings-block`,children:[N.jsx(`h3`,{children:t(`存储`)}),N.jsxs(`div`,{className:`settings-grid`,children:[N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`后端`)}),N.jsxs(`select`,{value:c.storageBackend||``,onChange:e=>d({storageBackend:e.target.value}),children:[N.jsx(`option`,{value:``,children:t(`本地（默认）`)}),N.jsx(`option`,{value:`local`,children:`local`}),N.jsx(`option`,{value:`oss`,children:`oss`})]})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`OSS 提供商`)}),N.jsx(`input`,{value:c.ossProvider||``,onChange:e=>d({ossProvider:e.target.value}),placeholder:`aliyun / s3 …`})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Bucket`}),N.jsx(`input`,{value:c.ossBucket||``,onChange:e=>d({ossBucket:e.target.value})})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Region`}),N.jsx(`input`,{value:c.ossRegion||``,onChange:e=>d({ossRegion:e.target.value})})]})]}),N.jsxs(`details`,{style:{marginTop:10},children:[N.jsx(`summary`,{children:t(`OSS 详细设置`)}),N.jsxs(`div`,{className:`settings-grid`,style:{marginTop:10},children:[N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Endpoint`}),N.jsx(`input`,{value:c.ossEndpoint||``,onChange:e=>d({ossEndpoint:e.target.value})})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`公开访问地址`)}),N.jsx(`input`,{value:c.ossPublicBaseUrl||``,onChange:e=>d({ossPublicBaseUrl:e.target.value})})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`路径前缀`)}),N.jsx(`input`,{value:c.ossPathPrefix||``,onChange:e=>d({ossPathPrefix:e.target.value}),placeholder:`vivat/`})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`对象有效期`)}),N.jsx(`input`,{value:c.ossObjectTtl||``,onChange:e=>d({ossObjectTtl:e.target.value}),placeholder:`7d`})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Access Key ID`}),N.jsx(`input`,{value:c.ossAccessKeyId||``,autoComplete:`off`,onChange:e=>d({ossAccessKeyId:e.target.value}),placeholder:t(`留空保持原值`)})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`Access Key Secret`}),N.jsx(`input`,{type:`password`,autoComplete:`new-password`,value:c.ossAccessKeySecret||``,onChange:e=>d({ossAccessKeySecret:e.target.value}),placeholder:t(`留空保持原值`)})]})]})]})]}),N.jsxs(`div`,{className:`settings-block`,children:[N.jsx(`h3`,{children:t(`工具`)}),N.jsxs(`div`,{className:`settings-grid`,children:[N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:t(`停用的工具（逗号分隔）`)}),N.jsx(`input`,{value:c.toolsDisabled||``,onChange:e=>d({toolsDisabled:e.target.value}),placeholder:t(`例如 vivat_delete`)})]}),N.jsxs(`label`,{className:`row gap-sm`,style:{alignSelf:`end`,paddingBottom:8},children:[N.jsx(`input`,{type:`checkbox`,checked:!!c.toolsAllowConfig,onChange:e=>d({toolsAllowConfig:e.target.checked})}),` `,t(`允许工具修改配置`)]})]})]}),N.jsxs(`details`,{className:`settings-block`,style:{paddingTop:0},children:[N.jsx(`summary`,{children:t(`模型能力（理解路由）`)}),N.jsxs(`label`,{className:`field`,style:{marginTop:10},children:[N.jsx(`span`,{className:`lab`,children:t(`models.capabilities · 键为 <provider>://<model>，值形如 {inputs:[text,image,audio,video], maxImages}`)}),N.jsx(`textarea`,{rows:6,value:c.modelsCapabilities||``,onChange:e=>d({modelsCapabilities:e.target.value})})]})]}),N.jsxs(`div`,{className:`row`,children:[N.jsx(`button`,{type:`button`,className:`primary`,onClick:()=>void f(),children:t(`保存配置`)}),o&&N.jsx(`span`,{className:`muted`,children:o})]}),N.jsxs(`details`,{className:`settings-block`,children:[N.jsx(`summary`,{children:t(`当前生效的配置（已脱敏）`)}),N.jsx(`div`,{style:{marginTop:10},children:N.jsx(mt,{value:n||{}})})]})]})}var rn=[{target:`asr`,label:`本地语音识别 (ASR)`,note:`SenseVoice-Small，本地转写默认模型`},{target:`embed`,label:`本地嵌入模型 (Embedding)`,note:`EmbeddingGemma 2 q4；安装模型不会自动建立索引，索引仍需显式建立`},{target:`cutout`,label:`本地抠图模型 (Cutout)`,note:`BiRefNet-lite 512 mix`}];function an(){let{t:e}=z(),t=ee(),[n,r]=_.useState(null),[i,a]=_.useState(``),o=_.useCallback(async()=>{try{let e=await O(`vivat_models`,{}),t=e.data?.data??e.data??{};r(t.localModels||{})}catch(e){t(F(e),`err`)}},[t]);_.useEffect(()=>{o()},[o]);let s=async(n,r,i)=>{a(r+`:`+i);try{let a=await O(`vivat_models`,{action:n,target:r,id:i});a.isError?t(a.text||a.error||e(`失败`),`err`):t(e(n===`install`?`已安装 {id}`:`已移除 {id}`,{id:i}),`ok`),await o()}catch(e){t(F(e),`err`)}finally{a(``)}};return N.jsxs(`div`,{className:`settings-section`,style:{maxWidth:760},children:[N.jsx(`h3`,{children:e(`本地模型（资源）`)}),N.jsx(`p`,{className:`muted`,children:e(`本地模型是资源：安装/移除只影响本机模型文件，不会自动建索引或修改资产库；嵌入索引仍需在资产页显式建立。`)}),rn.map(({target:t,label:r,note:a})=>N.jsxs(`div`,{className:`card`,style:{marginTop:12},children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsx(`strong`,{children:e(r)}),N.jsx(`span`,{className:`muted`,children:e(a)})]}),N.jsxs(`div`,{style:{marginTop:8},children:[(n?.[t]||[]).length===0&&N.jsx(`span`,{className:`muted`,children:e(`没有已注册的模型`)}),(n?.[t]||[]).map(n=>N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`,padding:`6px 0`},children:[N.jsx(`span`,{className:`mono`,children:n.id}),N.jsxs(`span`,{className:`row`,style:{gap:8,alignItems:`center`},children:[N.jsxs(`span`,{className:`muted`,children:[n.installed?e(`已安装`):e(`未安装`),n.bytes?` · ${Math.round(n.bytes/1048576)} MiB`:``]}),n.installed?N.jsx(`button`,{type:`button`,className:`sm danger`,disabled:!!i,onClick:()=>void s(`remove`,t,n.id),children:i===t+`:`+n.id?e(`处理中…`):e(`移除`)}):N.jsx(`button`,{type:`button`,className:`sm primary`,disabled:!!i,onClick:()=>void s(`install`,t,n.id),children:i===t+`:`+n.id?e(`安装中…`):e(`安装`)})]})]},n.id))]})]},t))]})}function on({assets:e,refreshAssets:t,section:n,onSection:r}){let{t:i}=z(),a=xt.some(e=>e.id===n)?n:`providers`;return N.jsxs(`div`,{children:[N.jsx(`div`,{className:`page-head`,children:N.jsxs(`div`,{children:[N.jsx(`h1`,{className:`page-title`,children:i(`设置`)}),N.jsx(`div`,{className:`page-sub`,children:i(`供应商、工具、用量与本地服务。`)})]})}),N.jsx(`div`,{className:`settings-tabs`,role:`tablist`,"aria-label":i(`设置分区`),children:xt.map(e=>N.jsx(`button`,{type:`button`,role:`tab`,"aria-selected":a===e.id,className:a===e.id?`active`:``,onClick:()=>r(e.id),children:i(e.label)},e.id))}),a===`providers`&&N.jsx(wt,{}),a===`local`&&N.jsx(an,{}),a===`tools`&&N.jsx(Tt,{assets:e,refreshAssets:t}),a===`usage`&&N.jsx(en,{}),a===`service`&&N.jsx(tn,{assets:e}),a===`config`&&N.jsx(nn,{})]})}var sn=e=>encodeURIComponent(e);function cn({timelinePath:e}){let t=ee(),[n,r]=_.useState(()=>{if(e)return e;try{return localStorage.getItem(`vivat.timelinePath`)||``}catch{return``}}),[i,a]=_.useState(``),[o,s]=_.useState(null),[c,l]=_.useState(null),[u,d]=_.useState(``),[f,p]=_.useState(``),[m,h]=_.useState(`[]`),[g,v]=_.useState(``),[y,b]=_.useState(!1),[S,w]=_.useState(null),[T,E]=_.useState(`0`),[D,O]=_.useState(`768`),[k,A]=_.useState(!1),[j,M]=_.useState(``),[P,te]=_.useState(null),[ne,I]=_.useState(`1`),[L,re]=_.useState(`4`),[ie,R]=_.useState(null),[z,ae]=_.useState(`mp4`),[oe,se]=_.useState(``),[ce,B]=_.useState(``),[V,H]=_.useState(!1),[le,ue]=_.useState(!1),[U,de]=_.useState(null);_.useEffect(()=>{e&&r(e)},[e]),_.useEffect(()=>{try{n&&localStorage.setItem(`vivat.timelinePath`,n)}catch{}},[n]);let W=async(e,n)=>{d(e),p(``);try{await n()}catch(e){let n=F(e);p(n),t(n,`err`)}finally{d(``)}},G=()=>n.trim()?!0:(t(`enter a timeline path first (directory holding index.tlml.html, or the file itself)`,`err`),!1),fe=()=>W(`preview`,async()=>{if(!G())return;let e=await x(`/api/timeline/preview?path=`+sn(n.trim()));a(e.url)}),pe=()=>W(`check`,async()=>{G()&&l(await x(`/api/timeline/check?path=`+sn(n.trim())))}),me=()=>W(`state`,async()=>{if(!G())return;let e=await x(`/api/timeline/state?path=`+sn(n.trim()));s(e),(typeof e.revision==`number`||typeof e.revision==`string`)&&v(String(e.revision))}),K=()=>W(`apply`,async()=>{if(!G())return;let e;try{e=JSON.parse(m)}catch(e){throw Error(`ops must be valid JSON: `+e.message)}if(!Array.isArray(e)||e.length===0)throw Error(`ops must be a non-empty JSON array of operations`);let r={path:n.trim(),ops:e,dry_run:y};g.trim()!==``&&(r.expected_revision=Number(g));let i=await C(`/api/timeline/apply`,r);w(i),t(i.dryRun?`apply dry-run ok`:`applied `+i.applied+` op(s) — revision `+i.revision,`ok`),typeof i.revision==`number`&&v(String(i.revision))}),he=()=>W(`snapshot`,async()=>{if(!G())return;let e=await C(`/api/timeline/snapshot`,{path:n.trim(),at:Number(T)||0,max_edge:Number(D)||0,transparent:k,...j?{format:j}:{}});te(e),t(`snapshot rendered`,`ok`)}),ge=()=>W(`storyboard`,async()=>{if(!G())return;let e=await C(`/api/timeline/storyboard`,{path:n.trim(),every:Number(ne)||0,columns:Number(L)||0});R(e),t(`storyboard rendered`,`ok`)}),_e=()=>W(`export`,async()=>{if(!G())return;let e=await C(`/api/timeline/export`,{path:n.trim(),container:z,quality:oe,...ce?{loudness_target:Number(ce)}:{},audio_only:V,...le?{transparent:!0}:{}});de(e),t(`export finished`,`ok`)}),ve=e=>{if(!e||!e.asset&&!e.dataUrl)return null;let t=e.asset;return N.jsxs(`div`,{className:`card`,style:{marginTop:8},children:[N.jsx(mt,{value:{mime:e.mime,bytes:e.bytes||e.size,chunks:e.chunks,duration:e.duration,warnings:e.warnings,scratch:e.scratch}}),t?N.jsx(nt,{asset:t}):N.jsx(`img`,{src:e.dataUrl,alt:`preview`,style:{maxWidth:`100%`}})]})};return N.jsxs(`div`,{children:[N.jsx(`h2`,{children:`Timeline`}),N.jsxs(`div`,{className:`card`,children:[N.jsx(`div`,{className:`row top-align`,children:N.jsxs(`label`,{className:`field grow`,style:{flex:1},children:[N.jsx(`span`,{className:`lab`,children:`Timeline path (directory holding index.tlml.html, or the file itself)`}),N.jsx(`input`,{value:n,onChange:e=>r(e.target.value),placeholder:`C:\\\\path\\\\to\\\\cut    or    ./cut/index.tlml.html`})]})}),N.jsxs(`div`,{className:`row`,style:{marginTop:8},children:[N.jsx(`button`,{className:`primary`,disabled:u===`preview`,onClick:fe,children:`Preview`}),N.jsx(`button`,{disabled:u===`check`,onClick:pe,children:`Check`}),N.jsx(`button`,{disabled:u===`state`,onClick:me,children:`State`}),N.jsx(`button`,{disabled:u===`snapshot`,onClick:he,children:`Snapshot`}),N.jsx(`button`,{disabled:u===`storyboard`,onClick:ge,children:`Storyboard`}),N.jsx(`button`,{disabled:u===`export`,onClick:_e,children:`Export`}),u&&N.jsxs(`span`,{className:`muted`,children:[`working: `,u,`…`]})]}),f&&N.jsx(`div`,{style:{color:`var(--err)`,marginTop:8},children:f})]}),i&&N.jsxs(`div`,{className:`card`,children:[N.jsx(`h3`,{children:`Preview`}),N.jsx(`div`,{style:{overflow:`hidden`,borderRadius:8,background:`#171717`},children:N.jsx(`iframe`,{className:`preview`,src:i,title:`timeline preview`,onLoad:e=>{let t=e.currentTarget;try{t.focus({preventScroll:!0})}catch{t.focus()}},style:{display:`block`,width:`100%`,height:420,border:0,background:`#171717`}})})]}),N.jsxs(`div`,{className:`card`,children:[N.jsx(`h3`,{children:`Apply ops`}),N.jsxs(`p`,{className:`muted`,children:[`Same ops as `,N.jsx(`code`,{children:`vivat timeline apply`}),` / `,N.jsx(`code`,{children:`vivat_timeline`}),`: a JSON array of operation objects (e.g. `,N.jsx(`code`,{children:`[{"op":"trim_clip","id":"clip-1","duration":2}]`}),`). Writes against the revision you read; a stale `,N.jsx(`code`,{children:`expected_revision`}),` is refused with 409.`]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:`ops (JSON array)`}),N.jsx(`textarea`,{rows:5,value:m,onChange:e=>h(e.target.value)})]}),N.jsxs(`div`,{className:`row`,style:{marginTop:8},children:[N.jsxs(`label`,{className:`field`,style:{maxWidth:160},children:[N.jsx(`span`,{className:`lab`,children:`expected_revision`}),N.jsx(`input`,{value:g,onChange:e=>v(e.target.value),placeholder:`(optional)`})]}),N.jsxs(`label`,{className:`row gap-sm`,style:{marginTop:18},children:[N.jsx(`input`,{type:`checkbox`,checked:y,onChange:e=>b(e.target.checked)}),` dry run`]}),N.jsx(`button`,{className:`primary`,style:{marginTop:18},disabled:u===`apply`,onClick:K,children:u===`apply`?`applying…`:`Apply`})]}),S&&N.jsxs(`div`,{style:{marginTop:10},children:[S.diff&&N.jsxs(N.Fragment,{children:[N.jsx(`h3`,{children:`Diff`}),N.jsx(`pre`,{className:`text`,children:S.diff})]}),N.jsxs(`details`,{children:[N.jsx(`summary`,{children:`apply result JSON`}),N.jsx(mt,{value:S})]})]})]}),N.jsxs(`div`,{className:`split`,children:[N.jsxs(`div`,{className:`card`,children:[N.jsx(`h3`,{children:`Snapshot`}),N.jsxs(`div`,{className:`row top-align`,children:[N.jsxs(`label`,{className:`field grow`,children:[`at (s)`,N.jsx(`input`,{type:`number`,value:T,onChange:e=>E(e.target.value)})]}),N.jsxs(`label`,{className:`field grow`,children:[`max_edge`,N.jsx(`input`,{type:`number`,value:D,onChange:e=>O(e.target.value)})]}),N.jsxs(`label`,{className:`field`,style:{maxWidth:120},children:[N.jsx(`span`,{className:`lab`,children:`format`}),N.jsxs(`select`,{value:j,onChange:e=>M(e.target.value),children:[N.jsx(`option`,{value:``,children:`auto`}),N.jsx(`option`,{value:`jpeg`,children:`jpeg`}),N.jsx(`option`,{value:`png`,children:`png`}),N.jsx(`option`,{value:`webp`,children:`webp`})]})]}),N.jsxs(`label`,{className:`row gap-sm`,style:{marginTop:18},children:[N.jsx(`input`,{type:`checkbox`,checked:k,onChange:e=>A(e.target.checked)}),` transparent`]})]}),P&&ve(P),P&&N.jsxs(`details`,{children:[N.jsx(`summary`,{children:`raw`}),N.jsx(mt,{value:P})]})]}),N.jsxs(`div`,{className:`card`,children:[N.jsx(`h3`,{children:`Storyboard`}),N.jsxs(`div`,{className:`row top-align`,children:[N.jsxs(`label`,{className:`field grow`,children:[`every (s)`,N.jsx(`input`,{type:`number`,value:ne,onChange:e=>I(e.target.value)})]}),N.jsxs(`label`,{className:`field grow`,children:[`columns`,N.jsx(`input`,{type:`number`,value:L,onChange:e=>re(e.target.value)})]})]}),ie&&ve(ie),ie&&N.jsxs(`details`,{children:[N.jsx(`summary`,{children:`raw`}),N.jsx(mt,{value:ie})]})]})]}),N.jsxs(`div`,{className:`card`,children:[N.jsx(`h3`,{children:`Export`}),N.jsxs(`div`,{className:`row top-align`,children:[N.jsxs(`label`,{className:`field`,style:{maxWidth:160},children:[N.jsx(`span`,{className:`lab`,children:`container`}),N.jsxs(`select`,{value:z,onChange:e=>ae(e.target.value),children:[N.jsx(`option`,{value:`mp4`,children:`mp4`}),N.jsx(`option`,{value:`webm`,children:`webm`}),N.jsx(`option`,{value:`gif`,children:`gif (transparent sticker)`}),N.jsx(`option`,{value:`webp`,children:`webp (transparent sticker, 8-bit alpha)`})]})]}),N.jsxs(`label`,{className:`field grow`,children:[`quality`,N.jsx(`input`,{value:oe,onChange:e=>se(e.target.value),placeholder:`e.g. high`})]}),N.jsxs(`label`,{className:`field`,style:{maxWidth:190},children:[N.jsx(`span`,{className:`lab`,children:`loudness`}),N.jsxs(`select`,{value:ce,onChange:e=>B(e.target.value),children:[N.jsx(`option`,{value:``,children:`as mixed`}),N.jsx(`option`,{value:`-14`,children:`-14 LUFS · short video`}),N.jsx(`option`,{value:`-16`,children:`-16 LUFS · podcast`}),N.jsx(`option`,{value:`-23`,children:`-23 LUFS · broadcast`})]})]}),N.jsxs(`label`,{className:`row gap-sm`,style:{marginTop:18},children:[N.jsx(`input`,{type:`checkbox`,checked:V,onChange:e=>H(e.target.checked)}),` audio only`]}),N.jsxs(`label`,{className:`row gap-sm`,style:{marginTop:18},title:`keep alpha as WebM VP9/VP8 alpha (container webm only)`,children:[N.jsx(`input`,{type:`checkbox`,checked:le,onChange:e=>ue(e.target.checked)}),` transparent`]})]}),U&&ve(U),U?.loudness&&N.jsxs(`div`,{className:`muted`,style:{marginTop:6},children:[`loudness target `,U.loudness.target,` LUFS · actual`,` `,U.loudness.integratedLufs==null?`—`:U.loudness.integratedLufs.toFixed(1),` LUFS`]}),U&&N.jsxs(`details`,{children:[N.jsx(`summary`,{children:`raw`}),N.jsx(mt,{value:U})]})]}),o&&N.jsxs(`div`,{className:`card`,children:[N.jsxs(`h3`,{children:[`State `,N.jsxs(`span`,{className:`badge`,children:[`revision `,o.revision]})]}),N.jsxs(`div`,{className:`kv`,children:[N.jsx(`span`,{className:`k`,children:`size`}),N.jsxs(`span`,{className:`v`,children:[o.width,`×`,o.height,` @ `,o.fps,` fps`]}),N.jsx(`span`,{className:`k`,children:`duration`}),N.jsxs(`span`,{className:`v`,children:[o.duration,`s`]}),N.jsx(`span`,{className:`k`,children:`tracks`}),N.jsx(`span`,{className:`v`,children:(o.tracks||[]).length}),N.jsx(`span`,{className:`k`,children:`clips`}),N.jsx(`span`,{className:`v`,children:(o.clips||[]).length}),N.jsx(`span`,{className:`k`,children:`overlays`}),N.jsx(`span`,{className:`v`,children:(o.overlays||[]).length})]}),(o.warnings||[]).length>0&&N.jsxs(`div`,{className:`muted`,children:[`warnings: `,(o.warnings||[]).join(`; `)]}),N.jsxs(`details`,{children:[N.jsx(`summary`,{children:`state JSON`}),N.jsx(mt,{value:o})]})]}),c&&N.jsxs(`div`,{className:`card`,children:[N.jsx(`h3`,{children:`Check`}),N.jsx(mt,{value:c})]})]})}function ln(e){if(!e)return[];let t=e.trim();if(!t.startsWith(`{`)&&!t.startsWith(`[`))return[];try{let e=JSON.parse(t),n=[],r=e=>{e&&typeof e==`object`&&typeof e.id==`string`&&(e.mediaType||e.mime)&&n.push(e)};return Array.isArray(e.assets)&&e.assets.forEach(r),e.asset&&r(e.asset),n}catch{return[]}}function un(e,t){return e?e.kind===`clip`?t(`clip {id}（轨道 {track}）`,{id:e.id,track:e.trackId}):e.kind===`overlay`?t(`overlay {id}（轨道 {track}）`,{id:e.id,track:e.trackId}):t(`轨道 {id}`,{id:e.id}):t(`当前没有选中对象`)}function dn({timelinePath:e,revision:t,selection:n,playheadStore:r,timelineId:i,timelineName:a,projectContext:o,onTimelineChanged:s}){let c=ee(),{t:l}=z(),[u,d]=_.useState([]),[f,p]=_.useState(``),[m,h]=_.useState([]),[g,v]=_.useState(``),[y,S]=_.useState(!1),[C,w]=_.useState([]),[T,E]=_.useState(()=>{try{return localStorage.getItem(`vivat.nle.agent`)||`editor`}catch{return`editor`}}),[D,O]=_.useState(!1),[k,A]=_.useState([]),[M,P]=_.useState(null),[te,ne]=_.useState(``),[I,L]=_.useState(``),[re,ie]=_.useState(``),[R,ae]=_.useState(null),[oe,se]=_.useState(``),[ce,B]=_.useState(!1),[V,H]=_.useState(!1),le=_.useRef({path:e,revision:t,selection:n,playheadStore:r,timelineId:i,timelineName:a,projectContext:o});le.current={path:e,revision:t,selection:n,playheadStore:r,timelineId:i,timelineName:a,projectContext:o};let ue=_.useRef(0),U=_.useCallback(()=>{x(`/api/agent/sessions`).then(e=>d(e.sessions||[])).catch(()=>{})},[]),de=_.useCallback(e=>{e?x(`/api/agent/sessions/`+encodeURIComponent(e)).then(e=>h(e.activePath||e.entries||[])).catch(()=>{}):h([])},[]);_.useEffect(()=>{U()},[U]),_.useEffect(()=>{x(`/api/agent/agents`).then(e=>w(e.agents||[])).catch(()=>{})},[]),_.useEffect(()=>{de(f)},[f,de]);let W=e=>{p(e),A([]),P(null),ne(``)},G=async()=>{let e=g.trim();if(!e){c(`enter a prompt first`,`err`);return}O(!0),ne(``),A([]),P(null),ae(null),se(``),ue.current=0;let t=le.current;try{let n={path:t.path,revision:t.revision,playhead:t.playheadStore.get(),...t.selection?{selection:t.selection}:{}};if(t.projectContext){n.vivat_project={root:t.projectContext.root,name:t.projectContext.name,manifest:t.projectContext.manifest,default_timeline:t.projectContext.defaultTimeline};let e=t.timelineId||t.projectContext.defaultTimeline||t.projectContext.timelines[0]?.id||``;n.vivat_timeline={id:e,name:t.timelineName||t.projectContext.timelines.find(t=>t.id===e)?.name||``,path:t.path,revision:t.revision},n.vivat_timelines=t.projectContext.timelines}let r={prompt:e,yes:y,background:!0,timeline_context:n};f&&(r.session=f),T&&(r.agent=T);let i=await b(`/api/agent/run`,{method:`POST`,headers:{"content-type":`application/json`},body:JSON.stringify(r)});L(i.run),ie(`running`),i.session&&i.session!==f&&p(i.session),v(``),U()}catch(e){let t=F(e);ne(t),c(t,`err`),O(!1)}};_.useEffect(()=>{if(!I)return;let e=!1,t,n=async()=>{try{let r=await x(`/api/agent/runs/`+encodeURIComponent(I));if(e)return;let i=r.events||[];A(i),ie(r.status),ae(r.pendingApproval||null);let a=Math.min(ue.current,i.length),o=i.slice(a);ue.current=i.length;for(let e of o)if(e.type===`tool_result`&&e.name===`vivat_timeline`&&!e.isError){s();break}if(r.status===`done`||r.status===`error`||r.status===`canceled`){O(!1),L(``),ie(``),ae(null),r.result?P(r.result):P(null),r.error&&(ne(r.error),c(r.error,`err`)),r.status===`done`&&s(),U(),de(r.session);return}t=window.setTimeout(n,600)}catch(t){if(!e){let e=F(t);ne(e),c(e,`err`),O(!1),L(``),ie(``)}}};return n(),()=>{e=!0,t&&window.clearTimeout(t)}},[I,U,de,s,c]);let fe=async e=>{if(I&&R){B(!0);try{let t={decision:e};oe.trim()&&(t.reason=oe.trim()),await b(`/api/agent/runs/`+encodeURIComponent(I)+`/approvals/`+encodeURIComponent(R.id)+`/decision`,{method:`POST`,headers:{"content-type":`application/json`},body:JSON.stringify(t)}),ae(null),se(``)}catch(e){c(F(e),`err`)}finally{B(!1)}}},pe=async()=>{if(I)try{await b(`/api/agent/runs/`+encodeURIComponent(I)+`/cancel`,{method:`POST`,headers:{"content-type":`application/json`},body:`{}`})}catch(e){c(F(e),`err`)}},me=()=>{n?v(l(`请根据当前选中的{sel}修改：`,{sel:un(n,l)})):c(l(`先在时间线或预览里选择一个对象`),`err`)};if(V)return N.jsx(`div`,{className:`nle-agent-collapsed`,children:N.jsxs(`button`,{type:`button`,className:`sm`,onClick:()=>H(!1),children:[`▸ Agent`,D?` · running`:``]})});let K=un(n,l);return N.jsxs(`div`,{className:`nle-agent`,children:[N.jsxs(`div`,{className:`nle-agent-head`,children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`,alignItems:`center`},children:[N.jsx(`strong`,{children:`Agent`}),N.jsxs(`div`,{className:`row gap-sm`,children:[N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:U,children:`↻`}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>W(``),children:`+ New`}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>H(!0),children:`✕`})]})]}),N.jsx(`div`,{className:`nle-agent-session-row`,children:N.jsxs(`select`,{value:f,onChange:e=>W(e.target.value),title:`Agent session`,children:[N.jsx(`option`,{value:``,children:`New session`}),u.map(e=>N.jsxs(`option`,{value:e.id,children:[e.title||e.id,` · `,j(e.updatedAt),` · `,e.entries]},e.id))]})}),N.jsxs(`div`,{className:`nle-agent-context muted`,children:[o?`${o.name} · `:``,l(`时间线 {title} rev {rev} · {sel}`,{title:a||i||``,rev:t,sel:K})]})]}),N.jsxs(`div`,{className:`nle-agent-log`,children:[m.slice(-4).map(e=>N.jsxs(`div`,{className:`nle-agent-entry ${e.type}`,children:[N.jsx(`span`,{className:`badge`,children:e.type===`tool_result`?e.name||`tool`:e.role||e.type}),e.content&&N.jsx(`div`,{className:`nle-agent-text`,children:e.content.length>1800?e.content.slice(0,1800)+`…`:e.content}),ln(e.content).map(e=>N.jsx(nt,{asset:e},e.id))]},e.id)),k.map((e,t)=>N.jsxs(`div`,{className:`nle-agent-event ${e.type}`,children:[e.type===`tool_call`&&N.jsxs(`span`,{className:`badge`,children:[`tool · `,e.name]}),e.type===`tool_result`&&N.jsxs(`span`,{className:`badge ${e.isError?`err`:``}`,children:[e.isError?`tool error`:`tool ok`,` · `,e.name]}),e.type===`approval_resolved`&&N.jsxs(`span`,{className:`badge ok`,children:[`✔ `,e.message||`approved`]}),e.type===`usage`&&N.jsxs(`span`,{className:`muted`,children:[`usage in `,e.message||``]}),e.type===`error`&&N.jsx(`span`,{className:`badge err`,children:e.message}),e.type===`text`&&e.text&&N.jsx(`div`,{className:`nle-agent-text`,children:e.text}),e.type===`tool_call`&&e.arguments&&Object.keys(e.arguments).length>0&&N.jsxs(`details`,{children:[N.jsx(`summary`,{children:`args`}),N.jsx(`pre`,{className:`json`,children:JSON.stringify(e.arguments,null,2)})]})]},`${e.type}-${t}`)),M&&N.jsxs(`div`,{className:`nle-agent-result`,children:[N.jsxs(`div`,{className:`row gap-sm`,children:[N.jsx(`span`,{className:`badge ok`,children:M.status}),N.jsxs(`span`,{className:`muted`,children:[M.steps,` steps · `,M.toolCalls,` tools`,M.usage?` · ${M.usage.inputTokens??0}/${M.usage.outputTokens??0} tokens`:``]})]}),M.text&&N.jsx(`div`,{className:`nle-agent-text`,children:M.text})]}),te&&N.jsx(`div`,{className:`nle-agent-error`,children:te})]}),R&&N.jsxs(`div`,{className:`nle-approval`,children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsx(`strong`,{children:`Approval needed`}),N.jsx(`span`,{className:`badge warn`,children:R.kind===`spend`?`paid tool`:`write tool`})]}),N.jsxs(`div`,{className:`mono`,children:[R.tool,R.action?` · `+R.action:``]}),R.summary&&N.jsx(`div`,{children:R.summary}),N.jsxs(`details`,{open:!0,children:[N.jsx(`summary`,{children:`arguments`}),N.jsx(`pre`,{className:`json`,children:JSON.stringify(R.args||{},null,2)})]}),N.jsx(`input`,{value:oe,onChange:e=>se(e.target.value),placeholder:`reason (optional)`}),N.jsxs(`div`,{className:`row gap-sm`,children:[N.jsx(`button`,{type:`button`,className:`primary sm`,disabled:ce,onClick:()=>fe(`approve`),children:`Approve once`}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:ce,onClick:()=>fe(`always`),children:`Always`}),N.jsx(`button`,{type:`button`,className:`danger sm`,disabled:ce,onClick:()=>fe(`reject`),children:`Reject`})]})]}),N.jsxs(`div`,{className:`nle-agent-composer`,children:[N.jsxs(`div`,{className:`nle-agent-quick`,children:[N.jsx(`button`,{type:`button`,className:`sm`,onClick:me,children:l(`修改选中内容`)}),N.jsx(`button`,{type:`button`,className:`sm`,onClick:()=>v(l(`请检查当前时间线（{path}）并告诉我有什么问题/建议：`,{path:e})),children:l(`检查时间线`)})]}),N.jsx(`textarea`,{rows:3,value:g,onChange:e=>v(e.target.value),placeholder:l(`让 Agent 修改当前时间线，例如：把选中的片段裁到 3 秒，并加一行字幕`),onKeyDown:e=>{(e.ctrlKey||e.metaKey)&&e.key===`Enter`&&G()}}),N.jsxs(`div`,{className:`nle-agent-controls`,children:[N.jsxs(`select`,{className:`nle-agent-select`,value:T,title:l(`选择 Agent 定义`),"aria-label":l(`Agent 定义`),onChange:e=>{let t=e.target.value;E(t);try{t?localStorage.setItem(`vivat.nle.agent`,t):localStorage.removeItem(`vivat.nle.agent`)}catch{}},children:[N.jsx(`option`,{value:``,children:l(`跟随会话 / 默认`)}),C.filter(e=>!e.error).map(e=>N.jsx(`option`,{value:e.id,title:e.description,children:e.name||e.id},e.id))]}),N.jsxs(`label`,{className:`nle-check`,title:`Allow paid generation and write tool calls without confirmation`,children:[N.jsx(`input`,{type:`checkbox`,checked:y,onChange:e=>S(e.target.checked)}),N.jsx(`span`,{children:`auto-approve`})]}),N.jsx(`span`,{className:`nle-tl-hint muted`,children:l(re===`waiting_approval`?`等待批准…`:D?`运行中…`:`Ctrl+Enter 发送`)}),N.jsx(`span`,{className:`spacer`}),D&&N.jsx(`button`,{type:`button`,className:`sm danger`,onClick:pe,children:`Cancel`}),N.jsx(`button`,{type:`button`,className:`primary sm`,disabled:D,onClick:G,children:D?`Running…`:`Run`})]})]})]})}function fn(e,t){if(!e||!t)return null;for(let n of e.tracks){let e=n.id??``;if(t.kind===`track`){if(e===t.id)return{type:`track`,track:n}}else if(t.kind===`clip`){let e=(n.clips??[]).find(e=>e.id===t.id);if(e)return{type:`clip`,clip:e,track:n}}else{let e=(n.overlays??[]).find(e=>e.id===t.id);if(e)return{type:`overlay`,overlay:e,track:n}}}return null}function pn(e,t){return!e||!t?e===t:e.kind!==t.kind||e.id!==t.id?!1:e.kind===`track`||t.kind!==`track`&&e.trackId===t.trackId}function mn(e,t){if(!e)return[];let n=[];for(let r of t){if(r.kind===`track`)continue;let t=e.tracks.find(e=>r.kind===`clip`?(e.clips??[]).some(e=>e.id===r.id):(e.overlays??[]).some(e=>e.id===r.id));if(t&&t.id){if(r.kind===`clip`){let e=(t.clips??[]).find(e=>e.id===r.id);e&&n.push({kind:`clip`,id:r.id,at:e.at||0,duration:e.for||0,trackId:t.id})}else{let e=(t.overlays??[]).find(e=>e.id===r.id);e&&n.push({kind:`overlay`,id:r.id,at:e.at||0,duration:e.for||0,trackId:t.id})}}}return n}var hn=.05,gn=(e,t,n)=>Math.min(n,Math.max(t,e));function _n(e){let t=Number(e.speed);return Number.isFinite(t)&&t>0?gn(t,.1,100):1}function vn(e,t,n){if(!e.id)return null;let r=e.id,i=Number(e.at)||0,a=Number(e.for)||0,o=Number(e.in)||0,s=_n(e);if(t===`tail`){let e=Math.max(hn,a+n);return Math.abs(e-a)<1e-6?null:{op:`trim_clip`,id:r,for:ar(e)}}let c=n;if(c<0){let t=e.freeze?i:Math.min(i,o/s);c=-Math.min(-c,Math.max(0,t))}if(c>0&&(c=Math.min(c,Math.max(0,a-hn))),Math.abs(c)<1e-6)return null;let l=Math.max(0,i+c),u=Math.max(hn,a-c),d=e.freeze?o:Math.max(0,o+c*s);return{op:`trim_clip`,id:r,at:ar(l),in:ar(d),for:ar(u)}}function yn(e,t){if(!e.id)return null;let n=Number(e.at)||0,r=n+(Number(e.for)||0),i=ar(t);return i<=n+1e-4||i>=r-1e-4?null:{op:`split_clip`,id:e.id,at:i}}var bn=e=>e.id?{op:`remove_clip`,id:e.id}:null,xn=e=>e.id?{op:`duplicate_clip`,id:e.id}:null,Sn=(e,t)=>e.id?{op:`update_overlay`,id:e.id,at:Math.max(0,ar(t))}:null;function Cn(e,t,n){if(!e.id)return null;let r=Number(e.at)||0,i=Number(e.for)||0;if(t===`tail`){let t=Math.max(hn,i+n);return Math.abs(t-i)<1e-6?null:{op:`update_overlay`,id:e.id,for:ar(t)}}let a=gn(n,-r,Math.max(0,i-hn));return Math.abs(a)<1e-6?null:{op:`update_overlay`,id:e.id,at:ar(Math.max(0,r+a)),for:ar(Math.max(hn,i-a))}}var wn=e=>e.id?{op:`remove_overlay`,id:e.id}:null;function Tn(e,t){return e.id?{op:`set_transform`,id:e.id,...t}:null}function En(e,t){return e.id?{op:`set_audio`,id:e.id,...t}:null}function er(e,t,n){return e.id?{op:`set_fade`,id:e.id,fadeIn:Math.max(0,t),fadeOut:Math.max(0,n)}:null}function tr(e,t){return e.id?{op:`set_track`,trackId:e.id,...t}:null}var nr=e=>({op:`add_track`,kind:e}),rr=(e,t)=>({op:`move_track`,trackId:e,index:t}),ir=e=>({op:`remove_track`,trackId:e});function ar(e){let t=Number(e);return Number.isFinite(t)?Math.round(t*1e3)/1e3:0}function or(e){let t=e.src||`clip`;return(t.split(/[\\/]/).pop()||t).replace(/\?.*$/,``)}function sr(e){if(e.kind===`shape`)return e.shape||`shape`;if(e.kind===`motion`)return e.componentId||`motion`;if(e.kind===`media`)return(e.src||`media`).split(/[\\/]/).pop()||`media`;let t=(e.text||``).trim().replace(/\s+/g,` `);return t?t.length>22?`${t.slice(0,22)}…`:t:e.kind}var cr=`noto-sans-sc`,lr=[{id:`noto-sans-sc`,label:`思源黑体`,family:`Noto Sans SC`,aliases:[`思源黑体`,`Source Han Sans SC`,`Noto Sans CJK SC`],license:`OFL-1.1`,category:`sans`},{id:`alibaba-puhuiti`,label:`阿里巴巴普惠体`,family:`Alibaba PuHuiTi 3.0`,aliases:[`阿里巴巴普惠体`,`Alibaba PuHuiTi`,`Alibaba PuHuiTi 2.0`,`Alibaba PuHuiTi 3.0`],license:`Alibaba PuHuiTi License (free commercial use)`,category:`sans`},{id:`noto-serif-sc`,label:`思源宋体`,family:`Noto Serif SC`,aliases:[`思源宋体`,`Source Han Serif SC`,`Noto Serif CJK SC`],license:`OFL-1.1`,category:`serif`},{id:`smiley-sans`,label:`得意黑`,family:`Smiley Sans`,aliases:[`得意黑`],license:`OFL-1.1`,category:`display`},{id:`lxgw-wenkai`,label:`霞鹜文楷`,family:`LXGW WenKai`,aliases:[`霞鹜文楷`],license:`OFL-1.1`,category:`serif`},{id:`sarasa-gothic`,label:`更纱黑体`,family:`Sarasa Gothic SC`,aliases:[`更纱黑体`,`Sarasa Gothic`],license:`OFL-1.1`,category:`sans`},{id:`zcool-kuaile`,label:`站酷快乐体`,family:`ZCOOL KuaiLe`,aliases:[`站酷快乐体`],license:`OFL-1.1`,category:`display`},{id:`zcool-qingke`,label:`站酷庆科黄油体`,family:`ZCOOL QingKe HuangYou`,aliases:[`站酷庆科黄油体`],license:`OFL-1.1`,category:`display`},{id:`zcool-xiaowei`,label:`站酷小薇`,family:`ZCOOL XiaoWei`,aliases:[`站酷小薇`],license:`OFL-1.1`,category:`serif`},{id:`ma-shan-zheng`,label:`马善政毛笔楷书`,family:`Ma Shan Zheng`,aliases:[`马善政毛笔楷书`],license:`OFL-1.1`,category:`hand`},{id:`zhi-mang-xing`,label:`志莽行书`,family:`Zhi Mang Xing`,aliases:[`志莽行书`],license:`OFL-1.1`,category:`hand`},{id:`long-cang`,label:`龙藏体`,family:`Long Cang`,aliases:[`龙藏体`],license:`OFL-1.1`,category:`hand`},{id:`jetbrains-mono`,label:`JetBrains Mono`,family:`JetBrains Mono`,aliases:[`JetBrains Mono`,`JetBrainsMono`],license:`OFL-1.1`,category:`mono`},{id:`noto-sans-mono`,label:`Noto Sans Mono`,family:`Noto Sans Mono`,aliases:[`Noto Sans Mono`],license:`OFL-1.1`,category:`mono`}],ur=e=>e.toLowerCase().replace(/^['"]|['"]$/g,``).replace(/[^a-z0-9\u3400-\u9fff]+/g,``);new Set(`微软雅黑.microsoftyahei.microsoftyaheiui.微软正黑体.microsoftjhenghei.microsoftjhengheiui.苹方.苹方简体.苹方繁体.pingfang.pingfangsc.pingfangtc.pingfanghk.pingfangui.冬青黑体.冬青黑体简体中文.hiraginosansgb.hiraginosans.华文黑体.华文细黑.华文宋体.华文楷体.华文仿宋.华文中宋.华文琥珀.华文彩云.华文新魏.华文行楷.华文隶书.stheiti.stxihei.stsong.stkaiti.stfangsong.stzhongsong.sthupo.stcaiyun.stxinwei.stxingkai.stliti.宋体.simsun.新宋体.nsimsun.黑体.simhei.楷体.simkai.kaiti.仿宋.simfang.fangsong.等线.dengxian.细明体.mingliu.新细明体.pmingliu.标楷体.dfkaisb.隶书.lisu.幼圆.youyuan.songtisc.songtihk.songtist.kaitisc.kaithk.heitisc.yuanti.yuantisc.sanfrancisco.sfpro.sfprodisplay.sfprotext.helveticaneue`.split(`.`).map(ur)),[`微软雅黑`,`microsoftyahei`,`microsoftjhenghei`,`微软正黑体`,`苹方`,`pingfang`,`冬青黑体`,`hiragino`,`方正`,`fangzheng`,`汉仪`,`hanyi`,`造字工房`,`华康`,`huakang`,`文鼎`,`arphic`,`蒙纳`,`monotype`,`字魂`,`上首`,`锐字`].map(ur);function dr(e){if(typeof e!=`string`||!e.trim())return;let t=ur(e.split(`,`)[0]??``);if(t)return lr.find(e=>[e.id.replace(/-/g,``),e.id,e.family,e.label,...e.aliases].some(e=>ur(e)===t))}var fr=lr.map(e=>e.id);function pr(e){return dr(e)?.id}function mr(e){return`fontFamily "${e}" is not a project font id. Use one of: ${fr.join(`, `)}. System fonts, CSS family stacks and generic families are refused — a fallback could pick a commercial system font.`}function hr(e){if(e==null||!e.trim())return lr[0];let t=dr(e);if(!t)throw Error(mr(e));return t}function gr(e){return hr(e).id}function _r(e){return`VivatTimelineFont-${e}`}function vr(e){return/\s/.test(e)?`"${e}"`:e}function yr(e){if(!e||!e.trim())return vr(lr[0].family);let t=dr(e);return t?vr(t.family):e.trim()}var br=new Set([`string`,`multiline`,`number`,`boolean`,`enum`,`color`,`asset`,`list`]),xr=e=>typeof e==`number`&&Number.isFinite(e);function Sr(e,t){let n=[];if(!e||typeof e!=`object`)return{issues:[{code:`motion-param-invalid`,path:t,message:`${t} must be an object.`}]};let r=e,i=typeof r.key==`string`?r.key.trim():``;i||n.push({code:`motion-param-key`,path:t,message:`${t}.key must be a non-empty string.`});let a=typeof r.type==`string`?r.type:``;if(br.has(a)||n.push({code:`motion-param-type`,path:t,message:`${t}.type must be one of ${[...br].join(`, `)}.`}),n.length>0)return{issues:n};let o={key:i,type:a};if(typeof r.label==`string`&&r.label.trim()&&(o.label=r.label.trim()),typeof r.description==`string`&&r.description.trim()&&(o.description=r.description.trim()),xr(r.min)&&(o.min=r.min),xr(r.max)&&(o.max=r.max),xr(r.step)&&r.step>0&&(o.step=r.step),a===`enum`){let e=Array.isArray(r.options)?r.options.filter(e=>typeof e==`string`&&e.length>0):[];e.length===0&&n.push({code:`motion-param-options`,path:t,message:`${t}.options must list enum values.`}),o.options=e}if(a===`number`&&o.min!==void 0&&o.max!==void 0&&o.min>o.max&&n.push({code:`motion-param-range`,path:t,message:`${t}.min cannot exceed max.`}),r.default!==void 0&&n.length===0){let e=Er(o,r.default);e.error?n.push({code:`motion-param-default`,path:t,message:`${t}.default: ${e.error}`}):o.default=e.value}return n.length>0?{issues:n}:{def:o,issues:n}}function Cr(e,t,n){if(!Array.isArray(e))return n.push({code:`motion-params-invalid`,path:t,message:`${t} must be an array.`}),[];let r=new Set,i=[];for(let[a,o]of e.entries()){let e=Sr(o,`${t}[${a}]`);n.push(...e.issues),e.def&&(r.has(e.def.key)?n.push({code:`motion-param-duplicate`,path:`${t}[${a}]`,message:`Duplicate parameter key "${e.def.key}".`}):(r.add(e.def.key),i.push(e.def)))}return i}function wr(e){let t=[];if(!e||typeof e!=`object`)return{manifest:null,issues:[{code:`motion-manifest-invalid`,message:`component.json must be a JSON object.`}]};let n=e;Array.isArray(n.contentParams)||t.push({code:`motion-content-params-required`,path:`contentParams`,message:`component.json must declare a contentParams array.`,hint:`Declare headline/copy/points/assets a person may edit, even if the list is empty for pure decoration.`});let r=Array.isArray(n.contentParams)?Cr(n.contentParams,`contentParams`,t):[],i=n.params===void 0?[]:Cr(n.params,`params`,t),a=new Set(r.map(e=>e.key));for(let[e,n]of i.entries())a.has(n.key)&&t.push({code:`motion-param-duplicate`,path:`params[${e}]`,message:`Parameter "${n.key}" is declared in both contentParams and params.`});let o={contentParams:r,...i.length>0?{params:i}:{}};if(typeof n.version==`number`&&Number.isInteger(n.version)&&n.version>0?o.version=n.version:n.version!==void 0&&t.push({code:`motion-version-invalid`,path:`version`,message:`version must be a positive integer.`}),n.three!==void 0&&(typeof n.three==`boolean`?o.three=n.three:t.push({code:`motion-three-invalid`,path:`three`,message:`three must be boolean.`})),n.fontFamily!==void 0){if(typeof n.fontFamily==`string`){let e=pr(n.fontFamily);e?o.fontFamily=e:t.push({code:`motion-font-invalid`,path:`fontFamily`,message:mr(n.fontFamily),hint:`Use a project font id and put its .ttf/.otf in timelines/fonts/.`})}else t.push({code:`motion-font-invalid`,path:`fontFamily`,message:`fontFamily must be a project font id string.`})}if(n.defaultDuration!==void 0){let e=Number(n.defaultDuration);Number.isFinite(e)&&e>0?o.defaultDuration=e:t.push({code:`motion-duration-invalid`,path:`defaultDuration`,message:`defaultDuration must be positive.`})}if(n.defaultBox!==void 0){let e=n.defaultBox;e&&typeof e==`object`&&[`x`,`y`,`w`,`h`].every(t=>xr(e[t]))?o.defaultBox={x:Math.min(1,Math.max(0,e.x)),y:Math.min(1,Math.max(0,e.y)),w:Math.min(1,Math.max(.01,e.w)),h:Math.min(1,Math.max(.01,e.h))}:t.push({code:`motion-box-invalid`,path:`defaultBox`,message:`defaultBox must have numeric x, y, w and h.`})}return t.length>0?{manifest:null,issues:t}:{manifest:o,issues:[]}}function Tr(e){return[...e.contentParams,...e.params??[]]}function Er(e,t){if(Array.isArray(t))return e.type===`list`?t.every(e=>typeof e==`string`)?{value:[...t]}:{error:`list entries must be strings`}:{error:`expects ${e.type}`};if(e.type===`list`){if(typeof t!=`string`)return{error:`expects a JSON string array`};try{let e=JSON.parse(t);return!Array.isArray(e)||!e.every(e=>typeof e==`string`)?{error:`expects a JSON string array`}:{value:e}}catch{return{error:`expects a JSON string array`}}}if(e.type===`number`){let n=typeof t==`number`?t:typeof t==`string`&&t.trim()!==``?Number(t):NaN;return Number.isFinite(n)?e.min!==void 0&&n<e.min?{error:`must be at least ${e.min}`}:e.max!==void 0&&n>e.max?{error:`must be at most ${e.max}`}:{value:n}:{error:`expects a number`}}if(e.type===`boolean`){if(typeof t==`boolean`)return{value:t};if(typeof t==`string`){let e=t.trim().toLowerCase();if(e===`true`||e===`1`)return{value:!0};if(e===`false`||e===`0`)return{value:!1}}return{error:`expects true or false`}}return typeof t==`string`?e.type===`enum`&&(!e.options||!e.options.includes(t))?{error:`must be one of: ${(e.options??[]).join(`, `)}`}:{value:t}:{error:`expects a string`}}function ei(e){if(!e||typeof e!=`object`||Array.isArray(e))return;let t={};for(let[n,r]of Object.entries(e)){let e=n.trim();e&&(typeof r==`string`||typeof r==`number`||typeof r==`boolean`||r===null?t[e]=r:Array.isArray(r)&&r.every(e=>typeof e==`string`)&&(t[e]=[...r]))}return Object.keys(t).length>0?t:void 0}function ti(e,t){let n={};for(let t of e?Tr(e):[])t.default!==void 0&&(n[t.key]=t.default);return t&&Object.assign(n,t),n}var ni={normal:{label:`正常`},multiply:{label:`正片叠底`},screen:{label:`滤色`},overlay:{label:`叠加`},darken:{label:`变暗`},lighten:{label:`变亮`},"soft-light":{label:`柔光`},difference:{label:`差值`}},ri=new Set(Object.keys(ni)),ii=e=>typeof e==`string`&&ri.has(e),ai=e=>!e||e===`normal`?`source-over`:e,oi={fade:{label:`淡入`},"slide-left":{label:`左滑入`},"slide-right":{label:`右滑入`},"slide-up":{label:`上滑入`},"slide-down":{label:`下滑入`},scale:{label:`缩放`},typewriter:{label:`打字机`}},si=e=>e.kind===`text`||e.kind===`caption`,ci={subtitle:{label:`字幕`,box:{x:.08,y:.78,w:.84,h:.16},style:{fontSize:46,color:`#ffffff`,align:`center`,backgroundColor:`rgba(0, 0, 0, 0.45)`,lineHeight:1.3}},title:{label:`标题`,box:{x:.1,y:.36,w:.8,h:.28},style:{fontSize:96,color:`#ffffff`,align:`center`,bold:!0,strokeColor:`#000000`,strokeWidth:4,lineHeight:1.15}},neon:{label:`花字`,box:{x:.1,y:.4,w:.8,h:.2},style:{fontSize:84,color:`#7df9ff`,align:`center`,bold:!0,strokeColor:`#0a2a3a`,strokeWidth:3,shadowColor:`#38f6ff`,shadowBlur:24,lineHeight:1.15}},label:{label:`标签`,box:{x:.06,y:.08,w:.4,h:.08},style:{fontSize:36,color:`#111111`,align:`center`,bold:!0,backgroundColor:`#ffe066`,lineHeight:1.2}}},li=new Set(Object.keys(ci)),ui=new Set(Object.keys(oi)),di=(e,t,n)=>Math.min(n,Math.max(t,e)),q=e=>typeof e==`number`&&Number.isFinite(e)?e:void 0;function fi(e){let t=e.preset?ci[e.preset]:void 0,n=e.box??t?.box??(e.kind===`media`?{x:.68,y:.06,w:.28,h:.28}:e.kind===`motion`?{x:0,y:0,w:1,h:1}:e.kind===`shape`?{x:.1,y:.3,w:.8,h:.4}:{x:.08,y:.78,w:.84,h:.16});return{x:di(n.x,0,1),y:di(n.y,0,1),w:di(n.w,.01,1),h:di(n.h,.01,1)}}function pi(e){return e.kind!==`media`||e.muted!==!1?0:di(e.volume??1,0,1)}var mi=e=>1-(1-e)**3,hi={linear:e=>e,"ease-in":e=>e*e,"ease-out":mi,"ease-in-out":e=>e<.5?4*e*e*e:1-(-2*e+2)**3/2,back:e=>e<=0?0:e>=1?1:1+2.70158*(e-1)**3+1.70158*(e-1)**2},gi={none:{label:`无`},pulse:{label:`脉冲`},float:{label:`漂浮`},sway:{label:`摇摆`},spin:{label:`旋转`}},_i=.2;function vi(e,t){let n={x:0,y:0,scale:1,rotate:0,opacity:1},r=e.keyframes;if(!r||r.length===0)return n;let i=[],a=n;for(let e of r)a={x:e.x??a.x,y:e.y??a.y,scale:e.scale??a.scale,rotate:e.rotate??a.rotate,opacity:e.opacity??a.opacity},i.push({...a,at:e.at,easing:e.easing??`linear`});if(t<=i[0].at)return i[0];let o=i[i.length-1];if(t>=o.at)return o;let s=0;for(let e=0;e<i.length-1;e++)if(t>=i[e].at&&t<i[e+1].at){s=e;break}let c=i[s],l=i[s+1]??c,u=l.at-c.at,d=u>0?di((t-c.at)/u,0,1):1,f=(hi[c.easing]??hi.linear)(d);return{x:c.x+(l.x-c.x)*f,y:c.y+(l.y-c.y)*f,scale:c.scale+(l.scale-c.scale)*f,rotate:c.rotate+(l.rotate-c.rotate)*f,opacity:c.opacity+(l.opacity-c.opacity)*f}}function yi(e,t){let n=(e.text??``).length,r=vi(e,t),i={opacity:r.opacity,offsetX:r.x,offsetY:r.y,scale:r.scale,rotate:r.rotate,visible:n},a=e.animation;if(!a)return i;let o=hi[a.easing??`ease-out`]??mi,s=Math.max(0,a.inDuration??.4),c=Math.max(0,a.outDuration??.3),l=Math.max(0,a.delay??0),u=t<l?0:s>0?di((t-l)/s,0,1):1,d=c>0?di((t-(e.duration-c))/c,0,1):0,f=o(u),p=di(f,0,1),m=di(o(d),0,1),h=p*(1-m),g=di(a.distance??_i,0,1),_=0,v=0,y=1,b=0,x=n,S=e.kind===`text`||e.kind===`caption`;switch(a.preset){case`fade`:break;case`slide-left`:_=-g*(1-f)-g*m;break;case`slide-right`:_=g*(1-f)+g*m;break;case`slide-up`:v=-g*(1-f)-g*m;break;case`slide-down`:v=g*(1-f)+g*m;break;case`scale`:y=(.6+.4*f)*(1-.2*m);break;case`typewriter`:S&&(x=Math.round(p*n))}let C=a.loop??`none`;if(C!==`none`&&t>=l){let e=Math.max(.2,a.loopPeriod??2),n=p*(1-m),r=Math.PI*2*Math.max(0,t-l)/e;C===`pulse`?y*=1+.06*n*Math.sin(r):C===`float`?v+=.025*n*Math.sin(r):C===`sway`?b+=3*n*Math.sin(r):C===`spin`&&(b+=360*((t-l)/e)*p)}return{opacity:di((a.preset===`typewriter`&&S?1-m:h)*r.opacity,0,1),offsetX:_+r.x,offsetY:v+r.y,scale:y*r.scale,rotate:b+r.rotate,visible:x}}function bi(e,t){return e.filter(e=>t>=e.start&&t<e.start+e.duration)}function xi(e){if(!e||typeof e!=`object`||Array.isArray(e))return;let t=e;if(!Array.isArray(t.colors))return;let n=t.colors.filter(e=>typeof e==`string`&&e.trim().length>0).map(e=>e.trim()).slice(0,8);if(n.length<2)return;let r=q(t.angle),i;if(Array.isArray(t.stops)&&t.stops.length===n.length){let e=t.stops.map(e=>q(e));e.every(e=>e!==void 0)&&(i=e.map(e=>Math.min(1,Math.max(0,e))))}return{...r===void 0?{}:{angle:r},colors:n,...i?{stops:i}:{}}}function Si(e){if(!e||typeof e!=`object`)return;let t=e,n={};if(typeof t.fontFamily==`string`&&t.fontFamily.trim()){let e=t.fontFamily.trim();n.fontFamily=pr(e)??e}let r=q(t.fontSize);r!==void 0&&r>0&&(n.fontSize=r);let i=q(t.fontWeight);i!==void 0&&i>=100&&i<=900&&(n.fontWeight=Math.round(i/100)*100);let a=q(t.letterSpacing);a!==void 0&&(n.letterSpacing=Math.min(200,Math.max(-50,a))),typeof t.color==`string`&&t.color.trim()&&(n.color=t.color.trim()),(t.align===`left`||t.align===`center`||t.align===`right`)&&(n.align=t.align),typeof t.bold==`boolean`&&(n.bold=t.bold),typeof t.italic==`boolean`&&(n.italic=t.italic),typeof t.strokeColor==`string`&&t.strokeColor.trim()&&(n.strokeColor=t.strokeColor.trim());let o=q(t.strokeWidth);o!==void 0&&o>=0&&(n.strokeWidth=o);let s=xi(t.gradient);s&&(n.gradient=s),typeof t.backgroundColor==`string`&&t.backgroundColor.trim()&&(n.backgroundColor=t.backgroundColor.trim());let c=xi(t.backgroundGradient);c&&(n.backgroundGradient=c);let l=q(t.backgroundRadius);l!==void 0&&l>=0&&(n.backgroundRadius=Math.min(400,l));let u=Ci(t.backgroundStroke);u&&(n.backgroundStroke=u),(t.backgroundFit===`text`||t.backgroundFit===`box`)&&(n.backgroundFit=t.backgroundFit);let d=q(t.backgroundPadding);d!==void 0&&d>=0&&(n.backgroundPadding=Math.min(200,d)),typeof t.shadowColor==`string`&&t.shadowColor.trim()&&(n.shadowColor=t.shadowColor.trim());let f=q(t.shadowBlur);f!==void 0&&f>=0&&(n.shadowBlur=f);let p=q(t.shadowOffsetX);p!==void 0&&(n.shadowOffsetX=Math.min(300,Math.max(-300,p)));let m=q(t.shadowOffsetY);m!==void 0&&(n.shadowOffsetY=Math.min(300,Math.max(-300,m)));let h=q(t.rotate);if(h!==void 0&&(n.rotate=Math.min(360,Math.max(-360,h))),t.underline&&typeof t.underline==`object`&&!Array.isArray(t.underline)){let e=t.underline,r=typeof e.color==`string`&&e.color.trim()?e.color.trim():void 0,i=q(e.width),a=q(e.offset),o={...r?{color:r}:{},...i!==void 0&&i>0?{width:Math.min(50,i)}:{},...a===void 0?{}:{offset:Math.min(100,Math.max(-50,a))}};Object.keys(o).length>0&&(n.underline=o)}let g=q(t.lineHeight);return g!==void 0&&g>0&&(n.lineHeight=g),t.typesetting===`vertical`&&(n.typesetting=`vertical`),Object.keys(n).length>0?n:void 0}function Ci(e){if(!e||typeof e!=`object`||Array.isArray(e))return;let t=e,n=q(t.width),r=typeof t.color==`string`?t.color.trim():``;if(!(n===void 0||n<=0||!r))return{width:Math.min(100,n),color:r}}var wi=new Set(Object.keys(hi)),Ti=new Set(Object.keys(gi));function Ei(e){if(!e||typeof e!=`object`)return;let t=e;if(typeof t.preset!=`string`||!ui.has(t.preset))return;let n=q(t.inDuration),r=q(t.outDuration),i=q(t.delay),a=q(t.distance),o=q(t.loopPeriod),s=typeof t.easing==`string`&&wi.has(t.easing)?t.easing:void 0,c=typeof t.loop==`string`&&Ti.has(t.loop)?t.loop:void 0;return{preset:t.preset,...n!==void 0&&n>=0?{inDuration:Math.min(10,n)}:{},...r!==void 0&&r>=0?{outDuration:Math.min(10,r)}:{},...i!==void 0&&i>0?{delay:Math.min(30,i)}:{},...s?{easing:s}:{},...a===void 0?{}:{distance:di(a,0,1)},...c?{loop:c}:{},...o===void 0?{}:{loopPeriod:di(o,.2,60)}}}function ea(e){if(!Array.isArray(e))return;let t=[];for(let n of e.slice(0,200)){if(!n||typeof n!=`object`||Array.isArray(n))continue;let e=n,r=q(e.at);if(r===void 0||r<0)continue;let i={at:r},a=q(e.x),o=q(e.y),s=q(e.scale),c=q(e.rotate),l=q(e.opacity);a!==void 0&&(i.x=a),o!==void 0&&(i.y=o),s!==void 0&&(i.scale=di(s,0,20)),c!==void 0&&(i.rotate=di(c,-3600,3600)),l!==void 0&&(i.opacity=di(l,0,1)),typeof e.easing==`string`&&wi.has(e.easing)&&(i.easing=e.easing),t.push(i)}if(t.length!==0)return t.sort((e,t)=>e.at-t.at),t}function ta(e){if(!e||typeof e!=`object`)return;let t=e,n=q(t.x),r=q(t.y),i=q(t.w),a=q(t.h);if(n!==void 0&&r!==void 0&&i!==void 0&&a!==void 0)return{x:di(n,0,1),y:di(r,0,1),w:di(i,.01,1),h:di(a,.01,1)}}function na(e){if(!e||typeof e!=`object`)return;let t=e,n=q(t.width);if(n===void 0||n<=0)return;let r=typeof t.color==`string`&&t.color.trim()?t.color.trim():`#ffffff`,i=q(t.radius);return{width:di(n,.5,40),color:r,...i===void 0?{}:{radius:di(i,0,.5)}}}function ra(e,t,n=`text`){if(!e||typeof e!=`object`)return null;let r=e,i=r.kind===`motion`?`motion`:r.kind===`media`?`media`:r.kind===`shape`?`shape`:r.kind===`caption`?`caption`:r.kind===`text`?`text`:n,a=typeof r.text==`string`?r.text:void 0,o=typeof r.src==`string`&&r.src.trim()?r.src.trim():void 0,s=typeof r.componentId==`string`&&r.componentId.trim()?r.componentId.trim():void 0;if(i===`media`&&!o||i===`motion`&&!s)return null;let c=Math.max(0,q(r.start)??0),l=Math.max(.05,q(r.duration)??2.5),u=typeof r.id==`string`&&r.id.trim()?r.id.trim():`ov-${t+1}`,d=ta(r.box),f=na(r.frame),p=Si(r.style),m=Ei(r.animation),h=ea(r.keyframes),g=q(r.in),_=q(r.opacity),v=ii(r.blendMode)&&r.blendMode!==`normal`?r.blendMode:void 0,y=q(r.volume);if(i===`motion`){let e=ei(r.params),t=q(r.componentVersion),n=q(r.seed);return{id:u,kind:`motion`,componentId:s,...t!==void 0&&Number.isInteger(t)&&t>0?{componentVersion:t}:{},...e?{params:e}:{},...n===void 0?{}:{seed:n},start:c,duration:l,...g===void 0?{}:{in:Math.max(0,g)},...d?{box:d}:{},..._===void 0?{}:{opacity:di(_,0,1)},...v?{blendMode:v}:{},...m?{animation:m}:{},...h?{keyframes:h}:{}}}if(i===`shape`){let e=r.shape===`ellipse`||r.shape===`line`||r.shape===`arrow`?r.shape:`rect`,t=typeof r.fill==`string`&&r.fill.trim()?r.fill.trim():void 0,n=xi(r.gradient),i=Ci(r.stroke),a=q(r.radius),o=q(r.rotate);return{id:u,kind:`shape`,shape:e,start:c,duration:l,box:d??{x:.1,y:.3,w:.8,h:.4},...t?{fill:t}:{},...n?{gradient:n}:{},...i?{stroke:i}:{},...a===void 0?{}:{radius:di(a,0,.5)},...o===void 0?{}:{rotate:Math.min(360,Math.max(-360,o))},..._===void 0?{}:{opacity:di(_,0,1)},...v?{blendMode:v}:{},...m?{animation:m}:{},...h?{keyframes:h}:{}}}return{id:u,kind:i,...i===`media`?{src:o}:{text:a??``},start:c,duration:l,...g===void 0?{}:{in:Math.max(0,g)},...d?{box:d}:{},...i===`media`&&f?{frame:f}:{},...typeof r.preset==`string`&&li.has(r.preset)?{preset:r.preset}:{},...p?{style:p}:{},..._===void 0?{}:{opacity:di(_,0,1)},...v?{blendMode:v}:{},...y===void 0?{}:{volume:di(y,0,1)},...typeof r.muted==`boolean`?{muted:r.muted}:{},...m?{animation:m}:{},...h?{keyframes:h}:{}}}var ia={color:`#00ff00`,similarity:.25,softness:.1,spill:.5},aa=.45,oa=e=>Math.min(1,Math.max(0,e)),sa=e=>Math.min(255,Math.max(0,e)),ca=e=>typeof e==`number`&&Number.isFinite(e)?e:void 0;function la(e){if(typeof e!=`string`)return null;let t=/^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(e.trim());if(!t)return null;let n=t[1],r=n.length===3?[...n].map(e=>e+e).join(``):n;return{r:parseInt(r.slice(0,2),16),g:parseInt(r.slice(2,4),16),b:parseInt(r.slice(4,6),16)}}function ua(e){let t=la(e);return t?`#${[t.r,t.g,t.b].map(e=>e.toString(16).padStart(2,`0`)).join(``)}`:null}function da(e){if(!e||typeof e!=`object`)return;let t=e,n=ua(t.color);if(n)return{color:n,similarity:oa(ca(t.similarity)??ia.similarity),softness:oa(ca(t.softness)??ia.softness),spill:oa(ca(t.spill)??ia.spill)}}function fa(e){if(!e)return null;let t=la(e.color);if(!t)return null;let n=oa(ca(e.similarity)??ia.similarity),r=oa(ca(e.softness)??ia.softness),i=oa(ca(e.spill)??ia.spill),a=-43*t.r-85*t.g+128*t.b+128>>8,o=128*t.r-107*t.g-21*t.b+128>>8;return{keyR:t.r,keyG:t.g,keyB:t.b,keyCb:a,keyCr:o,keyLen:Math.sqrt(a*a+o*o)||1,similarity:n,outer:Math.min(2,n+r),spill:i}}function pa(e,t,n,r){let{keyR:i,keyG:a,keyB:o,keyCb:s,keyCr:c,keyLen:l,similarity:u,outer:d,spill:f}=t,p=d-u,m=d+aa,h=s/l,g=c/l,_=i+a+o,v=_>0?u*.12:0,y=v*v,b=_>0?i/_:0,x=_>0?a/_:0,S=_>0?o/_:0,C=n!==void 0&&r!==void 0&&n>0&&r>0&&n*r*4===e.length,w=C?n:e.length/4,T=C?r:1,E=(u*128)**2,D=(d*128)**2,O=(m*128)**2,k=(l*1.15)**2,A=0,j=0,M=w-1,N=T-1;if(C){let t=w,n=T,r=-1,i=-1;for(let a=0;a<T;a+=1){let o=a*w;for(let s=0;s<w;s+=1)e[(o+s)*4+3]!==0&&(s<t&&(t=s),s>r&&(r=s),a<n&&(n=a),a>i&&(i=a))}if(r<0)return;A=t,j=n,M=r,N=i}for(let t=j;t<=N;t+=1){let n=(t*w+A)*4,r=(t*w+M)*4+3;for(let t=n;t<=r;t+=4){let n=e[t+3];if(n===0)continue;let r=e[t],d=e[t+1],m=e[t+2],_=-43*r-85*d+128*m+128>>8,v=128*r-107*d-21*m+128>>8,C=_-s,w=v-c,T=C*C+w*w,A;if(T<=E){e[t]=0,e[t+1]=0,e[t+2]=0,e[t+3]=0;continue}if(y>0){let n=r+d+m;if(n>0){let i=r/n-b,a=d/n-x,o=m/n-S;if(i*i+a*a+o*o<=y){e[t]=0,e[t+1]=0,e[t+2]=0,e[t+3]=0;continue}}}A=T>=D?1:(Math.sqrt(T)/128-u)/p;let j=_*h+v*g,M=T<=O;if(A>0&&M&&j>0&&_*_+v*v<=k){let e=1-Math.min(1,j/l);e<A&&(A=e)}if(A<=.02){e[t]=0,e[t+1]=0,e[t+2]=0,e[t+3]=0;continue}let N=r,P=d,ee=m;if(A<.999){let e=1-A;N=sa((r-e*i)/A),P=sa((d-e*a)/A),ee=sa((m-e*o)/A)}if(f>0&&(A<.999||M&&j>0)){let e=.299*N+.587*P+.114*ee,t=(ee-e)*.564,n=(N-e)*.713,r=t*h+n*g;if(r>0){let i=Math.sqrt(t*t+n*n),a=i>0?r/i:0,o=r*f*a,s=t-h*o,c=n-g*o;N=sa(e+1.402*c),P=sa(e-.344136*s-.714136*c),ee=sa(e+1.772*s)}}e[t]=N,e[t+1]=P,e[t+2]=ee,e[t+3]=A*n}}}var ma={color:`#ffffff`,width:4},ha=e=>Math.min(200,Math.max(0,e)),ga=e=>typeof e==`number`&&Number.isFinite(e)?e:void 0;function _a(e){if(!e||typeof e!=`object`)return;let t=e,n;if(!(n=t.color===void 0?ma.color:ua(t.color)))return;let r=ha(ga(t.width)??ma.width);if(!(r<=0))return{color:n,width:r}}function va(e){if(!e)return null;let t=la(e.color);if(!t)return null;let n=ha(ga(e.width)??ma.width);return n>0?{r:t.r,g:t.g,b:t.b,width:n}:null}function ya(e,t,n,r,i){let a=0;n[0]=0,r[0]=-1/0,r[1]=1/0;for(let t=1;t<i;t+=1){let i=0;for(;;){let o=n[a];if((i=(e[t]+t*t-e[o]-o*o)/(2*(t-o)))<=r[a])--a;else break}a+=1,n[a]=t,r[a]=i,r[a+1]=1/0}a=0;for(let o=0;o<i;o+=1){for(;r[a+1]<o;)a+=1;let i=n[a];t[o]=(o-i)*(o-i)+e[i]}}function ba(e,t,n,r){let i=r.width;if(!(i>0)||t<=0||n<=0)return;let a=t,o=n,s=-1,c=-1;for(let r=0;r<n;r+=1){let n=r*t;for(let i=0;i<t;i+=1)e[(n+i)*4+3]<128||(i<a&&(a=i),i>s&&(s=i),r<o&&(o=r),r>c&&(c=r))}if(s<0)return;let l=Math.ceil(i+1),u=Math.max(0,a-l),d=Math.max(0,o-l),f=Math.min(t-1,s+l),p=Math.min(n-1,c+l),m=f-u+1,h=p-d+1,g=Math.max(m,h),_=new Float64Array(g),v=new Float64Array(g),y=new Int32Array(g),b=new Float64Array(g+1),x=new Float64Array(m*h);for(let n=0;n<h;n+=1){let r=(d+n)*t+u;for(let t=0;t<m;t+=1)_[t]=e[(r+t)*4+3]>=128?0:1e12;ya(_,v,y,b,m);for(let e=0;e<m;e+=1)x[n*m+e]=v[e]}for(let e=0;e<m;e+=1){for(let t=0;t<h;t+=1)_[t]=x[t*m+e];ya(_,v,y,b,h);for(let t=0;t<h;t+=1)x[t*m+e]=v[t]}let{r:S,g:C,b:w}=r;for(let n=0;n<h;n+=1){let r=(d+n)*t+u;for(let t=0;t<m;t+=1){let a=Math.sqrt(x[n*m+t]),o=i+.5-a;if(o<=0)continue;o>1&&(o=1);let s=(r+t)*4,c=e[s+3]/255;if(c>=1)continue;let l=c+o*(1-c);if(l<=0)continue;let u=o*(1-c);e[s]=Math.round((e[s]*c+S*u)/l),e[s+1]=Math.round((e[s+1]*c+C*u)/l),e[s+2]=Math.round((e[s+2]*c+w*u)/l),e[s+3]=Math.round(l*255)}}}var xa={brightness:1,contrast:1,saturation:1,hue:0,blur:0},Sa={none:{label:`原片`,effect:xa},cinema:{label:`电影`,effect:{brightness:.97,contrast:1.14,saturation:.88,hue:-4,blur:0}},warm:{label:`暖阳`,effect:{brightness:1.04,contrast:1.02,saturation:1.08,hue:-10,blur:0}},cool:{label:`冷调`,effect:{brightness:.98,contrast:1.04,saturation:1.02,hue:12,blur:0}},vivid:{label:`鲜艳`,effect:{brightness:1.02,contrast:1.08,saturation:1.35,hue:0,blur:0}},mono:{label:`黑白`,effect:{brightness:1,contrast:1.06,saturation:0,hue:0,blur:0}},fade:{label:`褪色`,effect:{brightness:1.06,contrast:.9,saturation:.72,hue:0,blur:0}}},Ca=new Set(Object.keys(Sa)),wa=(e,t,n)=>Math.min(n,Math.max(t,e)),Ta=e=>typeof e==`number`&&Number.isFinite(e)?e:void 0;function Ea(e){if(!e)return xa;let t=e.preset&&e.preset!==`none`?Sa[e.preset]?.effect:void 0;return{brightness:wa(e.brightness??t?.brightness??1,0,2),contrast:wa(e.contrast??t?.contrast??1,0,2),saturation:wa(e.saturation??t?.saturation??1,0,2),hue:wa(e.hue??t?.hue??0,-180,180),blur:wa(e.blur??t?.blur??0,0,20)}}var eo=e=>Math.round(e*1e3)/1e3;function to(e){let t=[];return e.brightness!==1&&t.push(`brightness(${eo(e.brightness)})`),e.contrast!==1&&t.push(`contrast(${eo(e.contrast)})`),e.saturation!==1&&t.push(`saturate(${eo(e.saturation)})`),e.hue!==0&&t.push(`hue-rotate(${eo(e.hue)}deg)`),e.blur>0&&t.push(`blur(${eo(e.blur)}px)`),t.length>0?t.join(` `):`none`}function no(e){if(!e||typeof e!=`object`)return;let t=e,n={},r=Ta(t.brightness);r!==void 0&&r!==1&&(n.brightness=wa(r,0,2));let i=Ta(t.contrast);i!==void 0&&i!==1&&(n.contrast=wa(i,0,2));let a=Ta(t.saturation);a!==void 0&&a!==1&&(n.saturation=wa(a,0,2));let o=Ta(t.hue);o!==void 0&&o!==0&&(n.hue=wa(o,-180,180));let s=Ta(t.blur);if(s!==void 0&&s>0&&(n.blur=wa(s,0,20)),typeof t.preset==`string`&&t.preset!==`none`&&Ca.has(t.preset)&&(n.preset=t.preset),Array.isArray(t.regions)){let e=[];for(let n of t.regions){if(!n||typeof n!=`object`)continue;let t=n,r=t.mode===`mosaic`?`mosaic`:`blur`,i=wa(Ta(t.w)??.2,.01,1),a=wa(Ta(t.h)??.2,.01,1),o=wa(Ta(t.x)??0,0,1-i),s=wa(Ta(t.y)??0,0,1-a),c=wa(Ta(t.strength)??(r===`mosaic`?16:12),1,60);e.push({x:o,y:s,w:i,h:a,mode:r,strength:c})}e.length>0&&(n.regions=e)}let c=da(t.key);c&&(n.key=c);let l=_a(t.outline);return l&&(n.outline=l),Object.keys(n).length>0?n:void 0}var ro={threshold:-24,knee:30,ratio:4,attack:.003,release:.25},io={highpass:0,lowpass:0,bass:0,mid:0,treble:0,compress:!1,threshold:ro.threshold,ratio:ro.ratio,attack:ro.attack,release:ro.release,normalize:!1,denoise:!1},ao={low:180,mid:1200,high:6e3,midQ:1},oo=(e,t,n)=>Math.min(n,Math.max(t,e)),so=e=>typeof e==`number`&&Number.isFinite(e)?e:void 0,co=[`threshold`,`ratio`,`attack`,`release`],lo={threshold:[-60,0],ratio:[1,20],attack:[0,1],release:[0,2]};function uo(e){if(!e)return io;let t=co.some(t=>e[t]!==void 0);return{highpass:e.highpass?oo(e.highpass,20,500):0,lowpass:e.lowpass?oo(e.lowpass,500,2e4):0,bass:oo(e.bass??0,-12,12),mid:oo(e.mid??0,-12,12),treble:oo(e.treble??0,-12,12),compress:e.compress===!0||e.compress!==!1&&t,threshold:oo(e.threshold??ro.threshold,...lo.threshold),ratio:oo(e.ratio??ro.ratio,...lo.ratio),attack:oo(e.attack??ro.attack,...lo.attack),release:oo(e.release??ro.release,...lo.release),normalize:e.normalize===!0,denoise:e.denoise===!0}}var fo={voice:{highpass:80,bass:-2,mid:2,treble:2,compress:!0,normalize:!0},music:{bass:2,treble:1,normalize:!0},sfx:{highpass:60,treble:2,normalize:!0}},po=Object.keys(fo),mo=[`highpass`,`lowpass`,`bass`,`mid`,`treble`,`compress`,`threshold`,`ratio`,`attack`,`release`,`normalize`,`denoise`];function ho(e){for(let t of po){let n=uo(fo[t]);if(mo.every(t=>n[t]===e[t]))return t}return null}function go(e){if(!e||typeof e!=`object`)return;let t=e,n={},r=so(t.highpass);r!==void 0&&r>0&&(n.highpass=oo(r,20,500));let i=so(t.lowpass);i!==void 0&&i>0&&(n.lowpass=oo(i,500,2e4));for(let e of[`bass`,`mid`,`treble`]){let r=so(t[e]);r!==void 0&&r!==0&&(n[e]=oo(r,-12,12))}let a={};for(let e of co){let n=so(t[e]);if(n===void 0)continue;let[r,i]=lo[e],o=oo(n,r,i);o!==ro[e]&&(a[e]=o)}let o=Object.keys(a).length>0;return t.compress===!0?n.compress=!0:t.compress===!1&&o&&(n.compress=!1),Object.assign(n,a),t.normalize===!0&&(n.normalize=!0),t.denoise===!0&&(n.denoise=!0),Object.keys(n).length>0?n:void 0}function J({value:e,onCommit:t,step:n=.01,min:r,max:i,disabled:a,suffix:o}){let s=e===void 0||!Number.isFinite(e)?``:String(Math.round(e*1e3)/1e3),[c,l]=_.useState(s);return _.useEffect(()=>l(s),[s]),N.jsxs(`span`,{className:`nle-num-wrap`,children:[N.jsx(`input`,{type:`number`,value:c,step:n,min:r,max:i,disabled:a,onChange:e=>l(e.target.value),onBlur:()=>{if(c.trim()===s)return;let e=Number(c);if(!Number.isFinite(e)){l(s);return}let n=e;r!==void 0&&(n=Math.max(r,n)),i!==void 0&&(n=Math.min(i,n)),t(n)},onKeyDown:e=>{e.key===`Enter`&&e.target.blur(),e.key===`Escape`&&l(s)}}),o&&N.jsx(`span`,{className:`nle-num-suffix`,children:o})]})}function _o({value:e,onCommit:t,disabled:n,placeholder:r}){let[i,a]=_.useState(e);return _.useEffect(()=>a(e),[e]),N.jsx(`input`,{value:i,placeholder:r,disabled:n,onChange:e=>a(e.target.value),onBlur:()=>{i!==e&&t(i)},onKeyDown:t=>{t.key===`Enter`&&t.target.blur(),t.key===`Escape`&&a(e)}})}function vo({value:e,onCommit:t,disabled:n,rows:r=3,mono:i=!1}){let[a,o]=_.useState(e);return _.useEffect(()=>o(e),[e]),N.jsx(`textarea`,{rows:r,value:a,disabled:n,style:i?void 0:{fontFamily:`inherit`,fontSize:13},onChange:e=>o(e.target.value),onBlur:()=>{a!==e&&t(a)}})}function yo({checked:e,onChange:t,label:n,disabled:r}){return N.jsxs(`label`,{className:`nle-check`,children:[N.jsx(`input`,{type:`checkbox`,checked:e,disabled:r,onChange:e=>t(e.target.checked)}),N.jsx(`span`,{children:n})]})}function bo({title:e,children:t}){return N.jsxs(`div`,{className:`nle-insp-section`,children:[N.jsx(`div`,{className:`nle-insp-title`,children:e}),N.jsx(`div`,{className:`nle-insp-grid`,children:t})]})}function Y({label:e,children:t}){return N.jsxs(`label`,{className:`field nle-insp-field`,children:[N.jsx(`span`,{className:`lab`,children:e}),t]})}function xo(e,t,n=0){let r=Number(e?.[t]);return Number.isFinite(r)?r:n}var So={voice:`Voice`,music:`Music`,sfx:`Sound FX`};function Co({clip:e,disabled:t,onApply:n}){let r=e.audioEffect,i=uo(r),a=ho(i),o=e.id??``,s=t=>{let r=function(e,t){return e.id?{op:`set_audio_effect`,id:e.id,...t}:null}(e,t);r&&n([r],`set sound`)},c=t=>{var r;if(!o)return;let i=(r=e).id?{op:`set_audio_effect`,id:r.id,clear:!0}:null,a=i?[i]:[];t&&a.push({op:`set_audio_effect`,id:o,...fo[t]}),a.length>0&&n(a,`set sound preset`)};return N.jsxs(bo,{title:`Sound`,children:[N.jsxs(`div`,{className:`nle-insp-tone-presets`,children:[po.map(e=>N.jsx(`button`,{type:`button`,className:`sm${a===e?` active`:``}`,disabled:t,onClick:()=>c(e),children:So[e]},e)),N.jsx(`button`,{type:`button`,className:`sm ghost`,disabled:t||!r,onClick:()=>c(null),children:`Reset`})]}),N.jsx(Y,{label:`low cut (Hz)`,children:N.jsx(J,{value:i.highpass,step:10,min:0,max:500,disabled:t,onCommit:e=>s({highpass:e})})}),N.jsx(Y,{label:`high cut (Hz)`,children:N.jsx(J,{value:i.lowpass,step:100,min:0,max:2e4,disabled:t,onCommit:e=>s({lowpass:e})})}),N.jsx(Y,{label:`bass (dB)`,children:N.jsx(J,{value:i.bass,step:.5,min:-12,max:12,disabled:t,onCommit:e=>s({bass:e})})}),N.jsx(Y,{label:`mid (dB)`,children:N.jsx(J,{value:i.mid,step:.5,min:-12,max:12,disabled:t,onCommit:e=>s({mid:e})})}),N.jsx(Y,{label:`treble (dB)`,children:N.jsx(J,{value:i.treble,step:.5,min:-12,max:12,disabled:t,onCommit:e=>s({treble:e})})}),N.jsx(yo,{checked:i.compress,label:`compress`,disabled:t,onChange:e=>s({compress:e})}),N.jsx(yo,{checked:i.normalize,label:`even loudness`,disabled:t,onChange:e=>s({normalize:e})}),N.jsx(yo,{checked:i.denoise,label:`denoise`,disabled:t,onChange:e=>s({denoise:e})}),i.compress?N.jsxs(N.Fragment,{children:[N.jsx(Y,{label:`threshold (dB)`,children:N.jsx(J,{value:i.threshold,step:1,min:-60,max:0,disabled:t,onCommit:e=>s({threshold:e})})}),N.jsx(Y,{label:`ratio`,children:N.jsx(J,{value:i.ratio,step:.5,min:1,max:20,disabled:t,onCommit:e=>s({ratio:e})})}),N.jsx(Y,{label:`attack (ms)`,children:N.jsx(J,{value:Math.round(i.attack*1e3),step:1,min:0,max:1e3,disabled:t,onCommit:e=>s({attack:e/1e3})})}),N.jsx(Y,{label:`release (ms)`,children:N.jsx(J,{value:Math.round(i.release*1e3),step:10,min:0,max:2e3,disabled:t,onCommit:e=>s({release:e/1e3})})})]}):null]})}function wo({clip:e,disabled:t,onApply:n,pickingKeyColor:r,onToggleKeyPick:i}){let{p:a}=z(),o=e.id??``,s=(e,t)=>{e&&o&&n([e],t)},c=e.transform??{},l=e.crop??{},u=e.effect??{},d=e.fade??{fadeIn:0,fadeOut:0};return N.jsxs(N.Fragment,{children:[N.jsx(bo,{title:`Clip`,children:N.jsxs(`div`,{className:`nle-insp-kv`,children:[N.jsx(`span`,{children:`id`}),N.jsx(`code`,{children:o}),N.jsx(`span`,{children:`src`}),N.jsx(`code`,{title:e.src,children:e.src})]})}),N.jsxs(bo,{title:`Timing`,children:[N.jsx(Y,{label:`at (s)`,children:N.jsx(J,{value:e.at,step:.05,min:0,disabled:t,onCommit:e=>s({op:`trim_clip`,id:o,at:e},`move clip`)})}),N.jsx(Y,{label:`duration (s)`,children:N.jsx(J,{value:e.for,step:.05,min:.05,disabled:t,onCommit:e=>s({op:`trim_clip`,id:o,for:e},`trim clip`)})}),N.jsx(Y,{label:`in (s)`,children:N.jsx(J,{value:e.in??0,step:.05,min:0,disabled:t||e.freeze,onCommit:e=>s({op:`trim_clip`,id:o,in:e},`trim clip`)})}),N.jsx(Y,{label:`speed`,children:N.jsx(J,{value:_n(e),step:.1,min:.1,max:100,disabled:t||e.freeze,onCommit:t=>s(function(e,t){return e.id?{op:`set_speed`,id:e.id,speed:gn(t,.1,100),ripple:!1}:null}(e,t),`set speed`)})}),N.jsx(yo,{checked:e.freeze===!0,label:`freeze frame`,disabled:!0,onChange:()=>void 0}),N.jsx(yo,{checked:e.muted===!0,label:`muted`,disabled:t,onChange:t=>s(En(e,{muted:t}),`set audio`)})]}),N.jsxs(bo,{title:`Picture`,children:[N.jsx(Y,{label:`opacity`,children:N.jsx(J,{value:e.opacity??1,step:.05,min:0,max:1,disabled:t,onCommit:t=>s(function(e,t){return e.id?{op:`set_opacity`,id:e.id,opacity:gn(t,0,1)}:null}(e,t),`set opacity`)})}),N.jsx(Y,{label:`blend`,children:N.jsx(`select`,{value:e.blendMode??`normal`,disabled:t,onChange:e=>s({op:`set_blend_mode`,id:o,mode:e.target.value},`set blend mode`),children:Object.entries(ni).map(([e,t])=>N.jsx(`option`,{value:e,children:a(t.label)},e))})}),N.jsx(Y,{label:`x`,children:N.jsx(J,{value:xo(c,`x`),step:.01,disabled:t,onCommit:t=>s(Tn(e,{x:t}),`set transform`)})}),N.jsx(Y,{label:`y`,children:N.jsx(J,{value:xo(c,`y`),step:.01,disabled:t,onCommit:t=>s(Tn(e,{y:t}),`set transform`)})}),N.jsx(Y,{label:`scale`,children:N.jsx(J,{value:xo(c,`scale`,1),step:.05,min:.01,disabled:t,onCommit:t=>s(Tn(e,{scale:t}),`set transform`)})}),N.jsx(Y,{label:`rotation°`,children:N.jsx(J,{value:xo(c,`rotation`),step:1,disabled:t,onCommit:t=>s(Tn(e,{rotation:t}),`set transform`)})}),N.jsx(Y,{label:`radius`,children:N.jsx(J,{value:xo(c,`radius`),step:.01,min:0,max:.5,disabled:t,onCommit:t=>s(Tn(e,{radius:t}),`set transform`)})}),N.jsx(yo,{checked:c.flipX===!0,label:`flip x`,disabled:t,onChange:t=>s(Tn(e,{flipX:t}),`set transform`)})]}),N.jsxs(bo,{title:`Crop`,children:[N.jsx(Y,{label:`x`,children:N.jsx(J,{value:xo(l,`x`,0),step:.01,min:0,max:1,disabled:t,onCommit:e=>s({op:`set_crop`,id:o,x:e},`set crop`)})}),N.jsx(Y,{label:`y`,children:N.jsx(J,{value:xo(l,`y`,0),step:.01,min:0,max:1,disabled:t,onCommit:e=>s({op:`set_crop`,id:o,y:e},`set crop`)})}),N.jsx(Y,{label:`w`,children:N.jsx(J,{value:xo(l,`w`,1),step:.01,min:.02,max:1,disabled:t,onCommit:e=>s({op:`set_crop`,id:o,w:e},`set crop`)})}),N.jsx(Y,{label:`h`,children:N.jsx(J,{value:xo(l,`h`,1),step:.01,min:.02,max:1,disabled:t,onCommit:e=>s({op:`set_crop`,id:o,h:e},`set crop`)})})]}),N.jsxs(bo,{title:`Audio`,children:[N.jsx(Y,{label:`volume`,children:N.jsx(J,{value:e.volume??1,step:.05,min:0,max:1,disabled:t,onCommit:t=>s(En(e,{volume:t}),`set audio`)})}),N.jsx(Y,{label:`fade in (s)`,children:N.jsx(J,{value:d.fadeIn,step:.05,min:0,disabled:t,onCommit:t=>s(er(e,t,d.fadeOut),`set fade`)})}),N.jsx(Y,{label:`fade out (s)`,children:N.jsx(J,{value:d.fadeOut,step:.05,min:0,disabled:t,onCommit:t=>s(er(e,d.fadeIn,t),`set fade`)})}),N.jsx(Y,{label:`audio crossfade (s)`,children:N.jsx(J,{value:e.audioTransition?.duration??0,step:.05,min:0,disabled:t,onCommit:t=>s(function(e,t){return e.id?t<=0?{op:`clear_audio_transition`,id:e.id}:{op:`set_audio_transition`,id:e.id,kind:`crossfade`,duration:Math.max(.05,t)}:null}(e,t),`set audio transition`)})})]}),N.jsx(Co,{clip:e,disabled:t,onApply:n}),N.jsxs(bo,{title:`Effect`,children:[N.jsx(Y,{label:`preset`,children:N.jsx(`select`,{value:String(u.preset??`none`),disabled:t,onChange:e=>s({op:`set_effect`,id:o,preset:e.target.value},`set effect`),children:Object.entries(Sa).map(([e,t])=>N.jsx(`option`,{value:e,children:a(t.label)},e))})}),N.jsx(Y,{label:`brightness`,children:N.jsx(J,{value:xo(u,`brightness`,1),step:.02,min:0,max:2,disabled:t,onCommit:e=>s({op:`set_effect`,id:o,brightness:e},`set effect`)})}),N.jsx(Y,{label:`contrast`,children:N.jsx(J,{value:xo(u,`contrast`,1),step:.02,min:0,max:2,disabled:t,onCommit:e=>s({op:`set_effect`,id:o,contrast:e},`set effect`)})}),N.jsx(Y,{label:`saturation`,children:N.jsx(J,{value:xo(u,`saturation`,1),step:.02,min:0,max:2,disabled:t,onCommit:e=>s({op:`set_effect`,id:o,saturation:e},`set effect`)})}),N.jsx(Y,{label:`hue`,children:N.jsx(J,{value:xo(u,`hue`,0),step:1,min:-180,max:180,disabled:t,onCommit:e=>s({op:`set_effect`,id:o,hue:e},`set effect`)})}),N.jsx(Y,{label:`blur`,children:N.jsx(J,{value:xo(u,`blur`,0),step:.5,min:0,max:20,disabled:t,onCommit:e=>s({op:`set_effect`,id:o,blur:e},`set effect`)})})]}),N.jsx(To,{clip:e,disabled:t,onApply:n,pickingKeyColor:r,onToggleKeyPick:i}),N.jsx(Eo,{clip:e,disabled:t,onApply:n}),N.jsx(`div`,{className:`nle-insp-danger`,children:N.jsx(`button`,{type:`button`,className:`danger sm`,disabled:t,onClick:()=>s(bn(e),`remove clip`),children:`Delete clip`})})]})}function To({clip:e,disabled:t,onApply:n,pickingKeyColor:r,onToggleKeyPick:i}){let a=e.id??``,o=(e,t)=>{e&&a&&n([e],t)},s=(e.effect??{}).key,c=typeof s?.color==`string`?s.color:void 0,l=s&&c?{color:c,similarity:xo(s,`similarity`,ia.similarity),softness:xo(s,`softness`,ia.softness),spill:xo(s,`spill`,ia.spill)}:null,u=e=>o({op:`set_effect`,id:a,key:e},`set chroma key`);return N.jsx(bo,{title:`Chroma key`,children:l?N.jsxs(N.Fragment,{children:[N.jsxs(`div`,{className:`row gap-sm`,style:{flexWrap:`wrap`},children:[N.jsx(`input`,{type:`color`,"aria-label":`key colour`,value:l.color,disabled:t,onChange:e=>u({color:e.target.value})}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:t,onClick:()=>u({color:`#00ff00`}),children:`Green`}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:t,onClick:()=>u({color:`#0000ff`}),children:`Blue`}),i?N.jsx(`button`,{type:`button`,className:`sm${r?` active`:``}`,disabled:t,onClick:()=>i(a),children:r?`Cancel pick`:`Pick from preview`}):null,N.jsx(`button`,{type:`button`,className:`sm ghost`,disabled:t,onClick:()=>o({op:`set_effect`,id:a,clearKey:!0},`clear chroma key`),children:`Clear`})]}),N.jsx(Y,{label:`colour`,children:N.jsx(`code`,{children:l.color})}),N.jsx(Y,{label:`similarity`,children:N.jsx(J,{value:l.similarity,step:.01,min:0,max:1,disabled:t,onCommit:e=>u({similarity:e})})}),N.jsx(Y,{label:`edge`,children:N.jsx(J,{value:l.softness,step:.01,min:0,max:1,disabled:t,onCommit:e=>u({softness:e})})}),N.jsx(Y,{label:`spill`,children:N.jsx(J,{value:l.spill,step:.01,min:0,max:1,disabled:t,onCommit:e=>u({spill:e})})})]}):N.jsx(`button`,{type:`button`,className:`sm`,disabled:t,onClick:()=>o({op:`set_effect`,id:a,key:{...ia}},`set chroma key`),children:`Enable chroma key`})})}function Eo({clip:e,disabled:t,onApply:n}){let r=e.id??``,i=(e,t)=>{e&&r&&n([e],t)},a=(e.effect??{}).outline,o=typeof a?.color==`string`?a.color:void 0,s=a&&o?{color:o,width:xo(a,`width`,ma.width)}:null,c=e=>i({op:`set_effect`,id:r,outline:e},`set outline`);return N.jsx(bo,{title:`Outline`,children:s?N.jsxs(N.Fragment,{children:[N.jsxs(`div`,{className:`row gap-sm`,style:{flexWrap:`wrap`},children:[N.jsx(`input`,{type:`color`,"aria-label":`outline colour`,value:s.color,disabled:t,onChange:e=>c({color:e.target.value})}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:t,onClick:()=>c({color:`#ffffff`}),children:`White`}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:t,onClick:()=>c({color:`#000000`}),children:`Black`}),N.jsx(`button`,{type:`button`,className:`sm ghost`,disabled:t,onClick:()=>i({op:`set_effect`,id:r,clearOutline:!0},`clear outline`),children:`Clear`})]}),N.jsx(Y,{label:`colour`,children:N.jsx(`code`,{children:s.color})}),N.jsx(Y,{label:`width (px)`,children:N.jsx(J,{value:s.width,step:1,min:1,max:200,disabled:t,onCommit:e=>c({width:e})})})]}):N.jsx(`button`,{type:`button`,className:`sm`,disabled:t,onClick:()=>i({op:`set_effect`,id:r,outline:{...ma}},`set outline`),children:`Enable outline`})})}function es({overlay:e,disabled:t,onApply:n}){let{p:r}=z(),i=e.id??``,a=(e,t)=>{i&&n([{op:`update_overlay`,id:i,...e}],t)},o=(e,t)=>{e&&n([e],t)},s=e.box,c=e.style??{},l=e.animation??{},u=e.frame??{},d=e.stroke??{},f=e.kind===`text`||e.kind===`caption`,[p,m]=_.useState(()=>JSON.stringify(e.params??{},null,2));_.useEffect(()=>{m(JSON.stringify(e.params??{},null,2))},[e.id,e.params]);let h=(e,t)=>{a({style:{[e]:t}},`update style`)};return N.jsxs(N.Fragment,{children:[N.jsx(bo,{title:`Overlay · ${e.kind}`,children:N.jsxs(`div`,{className:`nle-insp-kv`,children:[N.jsx(`span`,{children:`id`}),N.jsx(`code`,{children:i}),e.src&&N.jsxs(N.Fragment,{children:[N.jsx(`span`,{children:`src`}),N.jsx(`code`,{title:e.src,children:e.src})]}),e.componentId&&N.jsxs(N.Fragment,{children:[N.jsx(`span`,{children:`component`}),N.jsx(`code`,{children:e.componentId})]})]})}),f&&N.jsxs(bo,{title:`Text`,children:[N.jsx(Y,{label:`text`,children:N.jsx(vo,{value:e.text??``,rows:3,disabled:t,onCommit:e=>a({text:e},`update text`)})}),N.jsx(Y,{label:`preset`,children:N.jsxs(`select`,{value:e.preset??``,disabled:t,onChange:e=>a({preset:e.target.value},`update preset`),children:[N.jsx(`option`,{value:``,children:`(none)`}),Object.entries(ci).map(([e,t])=>N.jsx(`option`,{value:e,children:r(t.label)},e))]})}),N.jsx(Y,{label:`font`,children:N.jsx(`select`,{value:String(c.fontFamily??`noto-sans-sc`),disabled:t,onChange:e=>h(`fontFamily`,e.target.value),children:fr.map(e=>N.jsx(`option`,{value:e,children:e},e))})}),N.jsx(Y,{label:`size`,children:N.jsx(J,{value:Number(c.fontSize)||48,step:1,min:6,max:400,disabled:t,onCommit:e=>h(`fontSize`,e)})}),N.jsx(Y,{label:`color`,children:N.jsx(`input`,{type:`color`,value:typeof c.color==`string`?c.color:`#ffffff`,disabled:t,onChange:e=>h(`color`,e.target.value)})}),N.jsx(Y,{label:`align`,children:N.jsxs(`select`,{value:String(c.align??`center`),disabled:t,onChange:e=>h(`align`,e.target.value),children:[N.jsx(`option`,{value:`left`,children:`left`}),N.jsx(`option`,{value:`center`,children:`center`}),N.jsx(`option`,{value:`right`,children:`right`})]})})]}),N.jsxs(bo,{title:`Timing`,children:[N.jsx(Y,{label:`at (s)`,children:N.jsx(J,{value:e.at,step:.05,min:0,disabled:t,onCommit:e=>a({at:e},`move overlay`)})}),N.jsx(Y,{label:`duration (s)`,children:N.jsx(J,{value:e.for,step:.05,min:.05,disabled:t,onCommit:e=>a({for:e},`trim overlay`)})}),e.kind===`media`&&N.jsx(Y,{label:`in (s)`,children:N.jsx(J,{value:e.in??0,step:.05,min:0,disabled:t,onCommit:e=>a({in:e},`update overlay`)})})]}),N.jsxs(bo,{title:`Box & opacity`,children:[N.jsx(Y,{label:`x`,children:N.jsx(J,{value:s?.x??.1,step:.01,disabled:t,onCommit:e=>a({box:{x:e}},`update box`)})}),N.jsx(Y,{label:`y`,children:N.jsx(J,{value:s?.y??.1,step:.01,disabled:t,onCommit:e=>a({box:{y:e}},`update box`)})}),N.jsx(Y,{label:`w`,children:N.jsx(J,{value:s?.w??.8,step:.01,min:.01,disabled:t,onCommit:e=>a({box:{w:e}},`update box`)})}),N.jsx(Y,{label:`h`,children:N.jsx(J,{value:s?.h??.2,step:.01,min:.01,disabled:t,onCommit:e=>a({box:{h:e}},`update box`)})}),N.jsx(Y,{label:`opacity`,children:N.jsx(J,{value:e.opacity??1,step:.05,min:0,max:1,disabled:t,onCommit:e=>a({opacity:e},`update opacity`)})}),N.jsx(Y,{label:`blend`,children:N.jsx(`select`,{value:e.blendMode??`normal`,disabled:t,onChange:e=>o({op:`set_blend_mode`,id:i,mode:e.target.value},`set blend mode`),children:Object.entries(ni).map(([e,t])=>N.jsx(`option`,{value:e,children:r(t.label)},e))})})]}),e.kind===`shape`&&N.jsxs(bo,{title:`Shape`,children:[N.jsx(Y,{label:`shape`,children:N.jsxs(`select`,{value:e.shape??`rect`,disabled:t,onChange:e=>a({shape:e.target.value},`update shape`),children:[N.jsx(`option`,{value:`rect`,children:`rect`}),N.jsx(`option`,{value:`ellipse`,children:`ellipse`}),N.jsx(`option`,{value:`line`,children:`line`}),N.jsx(`option`,{value:`arrow`,children:`arrow`})]})}),N.jsx(Y,{label:`fill`,children:N.jsx(`input`,{type:`color`,value:e.fill??`#de3b67`,disabled:t,onChange:e=>a({fill:e.target.value},`update shape`)})}),N.jsx(Y,{label:`radius`,children:N.jsx(J,{value:e.radius??0,step:.01,min:0,max:.5,disabled:t,onCommit:e=>a({radius:e},`update shape`)})}),N.jsx(Y,{label:`rotate°`,children:N.jsx(J,{value:e.rotate??0,step:1,disabled:t,onCommit:e=>a({rotate:e},`update shape`)})}),N.jsx(Y,{label:`stroke width`,children:N.jsx(J,{value:Number(d.width)||0,step:.5,min:0,max:40,disabled:t,onCommit:e=>a({stroke:e>0?{width:e,color:String(d.color||`#ffffff`)}:null},`update stroke`)})}),N.jsx(Y,{label:`stroke color`,children:N.jsx(`input`,{type:`color`,value:typeof d.color==`string`?d.color:`#ffffff`,disabled:t,onChange:e=>a({stroke:{width:Number(d.width)||1,color:e.target.value}},`update stroke`)})})]}),e.kind===`motion`&&N.jsxs(bo,{title:`Motion`,children:[N.jsx(Y,{label:`seed`,children:N.jsx(J,{value:e.seed??0,step:1,disabled:t,onCommit:e=>a({seed:e},`update motion seed`)})}),N.jsx(Y,{label:`params (JSON)`,children:N.jsx(vo,{value:p,rows:5,mono:!0,disabled:t,onCommit:t=>{m(t);try{let e=JSON.parse(t||`{}`);if(!e||typeof e!=`object`||Array.isArray(e))throw Error(`bad`);a({params:e},`update motion params`)}catch{m(JSON.stringify(e.params??{},null,2))}}})})]}),e.kind===`media`&&N.jsxs(bo,{title:`Media`,children:[N.jsx(Y,{label:`volume`,children:N.jsx(J,{value:e.volume??1,step:.05,min:0,max:1,disabled:t,onCommit:e=>a({volume:e},`update volume`)})}),N.jsx(yo,{checked:e.muted===!1,label:`play sound`,disabled:t,onChange:e=>a({muted:!e},`update media audio`)}),N.jsx(Y,{label:`frame width`,children:N.jsx(J,{value:Number(u.width)||0,step:1,min:0,max:40,disabled:t,onCommit:e=>o({op:`set_overlay_frame`,id:i,width:e,color:String(u.color||`#ffffff`),radius:Number(u.radius)||0},`set frame`)})}),N.jsx(Y,{label:`frame color`,children:N.jsx(`input`,{type:`color`,value:typeof u.color==`string`?u.color:`#ffffff`,disabled:t,onChange:e=>o({op:`set_overlay_frame`,id:i,width:Number(u.width)||6,color:e.target.value,radius:Number(u.radius)||0},`set frame`)})})]}),e.kind!==`media`&&N.jsxs(bo,{title:`Animation`,children:[N.jsx(Y,{label:`preset`,children:N.jsxs(`select`,{value:String(l.preset??``),disabled:t,onChange:e=>{let t=e.target.value;o(t?{op:`set_overlay_animation`,id:i,preset:t}:{op:`set_overlay_animation`,id:i,clear:!0},`set animation`)},children:[N.jsx(`option`,{value:``,children:`(none)`}),Object.entries(oi).map(([e,t])=>N.jsx(`option`,{value:e,children:r(t.label)},e))]})}),N.jsx(Y,{label:`in (s)`,children:N.jsx(J,{value:Number(l.inDuration)||0,step:.05,min:0,disabled:t||!l.preset,onCommit:e=>a({animation:{preset:String(l.preset||`fade`),inDuration:e,outDuration:Number(l.outDuration)||0}},`set animation`)})}),N.jsx(Y,{label:`out (s)`,children:N.jsx(J,{value:Number(l.outDuration)||0,step:.05,min:0,disabled:t||!l.preset,onCommit:e=>a({animation:{preset:String(l.preset||`fade`),inDuration:Number(l.inDuration)||0,outDuration:e}},`set animation`)})})]}),N.jsx(`div`,{className:`nle-insp-danger`,children:N.jsx(`button`,{type:`button`,className:`danger sm`,disabled:t,onClick:()=>void n([wn(e)],`remove overlay`),children:`Delete overlay`})})]})}function ts({track:e,disabled:t,onApply:n}){let r=e.id??``,i=t=>{if(!r)return;let i=tr(e,t);i&&n([i],`update track`)},a=t=>{if(!r)return;let i=function(e,t){return e.id?{op:`set_track_audio`,trackId:e.id,...t}:null}(e,t);i&&n([i],`track audio`)},o=e.fade??{fadeIn:0,fadeOut:0},[s,c]=_.useState(JSON.stringify(e.style??{},null,2));return _.useEffect(()=>c(JSON.stringify(e.style??{},null,2)),[e.id,e.style]),N.jsx(N.Fragment,{children:N.jsxs(bo,{title:`Track · ${e.kind}`,children:[N.jsxs(`div`,{className:`nle-insp-kv`,children:[N.jsx(`span`,{children:`id`}),N.jsx(`code`,{children:r}),N.jsx(`span`,{children:`kind`}),N.jsx(`code`,{children:e.kind})]}),e.kind!==`audio`&&N.jsx(yo,{checked:e.hidden===!0,label:`hidden`,disabled:t,onChange:e=>i({hidden:e})}),N.jsx(yo,{checked:e.locked===!0,label:`locked`,disabled:t,onChange:e=>i({locked:e})}),N.jsx(yo,{checked:e.muted===!0,label:`muted`,disabled:t,onChange:e=>i({muted:e})}),N.jsx(yo,{checked:e.solo===!0,label:`solo`,disabled:t,onChange:e=>i({solo:e})}),e.kind!==`caption`&&e.kind!==`text`&&e.kind!==`graphics`&&N.jsxs(N.Fragment,{children:[N.jsx(Y,{label:`volume`,children:N.jsx(J,{value:e.volume??1,step:.05,min:0,max:1,disabled:t,onCommit:e=>a({volume:e})})}),N.jsx(Y,{label:`fade in (s)`,children:N.jsx(J,{value:o.fadeIn,step:.05,min:0,disabled:t,onCommit:e=>a({fadeIn:e,fadeOut:o.fadeOut})})}),N.jsx(Y,{label:`fade out (s)`,children:N.jsx(J,{value:o.fadeOut,step:.05,min:0,disabled:t,onCommit:e=>a({fadeIn:o.fadeIn,fadeOut:e})})})]}),N.jsx(Y,{label:`language`,children:N.jsx(_o,{value:e.language??``,disabled:t,placeholder:`zh-CN / en`,onCommit:e=>i({language:e})})}),N.jsx(Y,{label:`style (JSON)`,children:N.jsx(vo,{value:s,rows:5,mono:!0,disabled:t,onCommit:t=>{c(t);try{let e=JSON.parse(t||`{}`);if(!e||typeof e!=`object`||Array.isArray(e))throw Error(`bad`);i({style:e})}catch{c(JSON.stringify(e.style??{},null,2))}}})})]})})}function ns({doc:e,disabled:t,onApply:n}){let r=e.masterFade??{fadeIn:0,fadeOut:0},i=(e,t)=>{n([{op:`set_master_fade`,fadeIn:e,fadeOut:t}],`master fade`)};return N.jsxs(bo,{title:`Master audio`,children:[N.jsx(Y,{label:`fade in (s)`,children:N.jsx(J,{value:r.fadeIn,step:.05,min:0,disabled:t,onCommit:e=>i(e,r.fadeOut)})}),N.jsx(Y,{label:`fade out (s)`,children:N.jsx(J,{value:r.fadeOut,step:.05,min:0,disabled:t,onCommit:e=>i(r.fadeIn,e)})})]})}function rs({doc:e,selected:t,selection:n,onApply:r,disabled:i,pickingKeyColor:a,onToggleKeyPick:o}){let{t:s}=z(),c=t??fn(e,n);return N.jsxs(`div`,{className:`nle-inspector`,children:[!c&&N.jsx(`div`,{className:`nle-insp-empty muted`,children:s(`选择时间线上的 clip、overlay 或轨道查看属性；也可以直接在预览画面上点击/拖动 overlay。`)}),c?.type===`clip`&&N.jsx(wo,{clip:c.clip,disabled:i===!0,onApply:r,pickingKeyColor:a,onToggleKeyPick:o}),c?.type===`overlay`&&N.jsx(es,{overlay:c.overlay,disabled:i===!0,onApply:r}),c?.type===`track`&&N.jsx(ts,{track:c.track,disabled:i===!0,onApply:r}),N.jsx(ns,{doc:e,disabled:i===!0,onApply:r})]})}function is(e,t,n){let r=null;for(let i of t){let t=Math.abs(e-i);t>n||(r===null||t<Math.abs(e-r))&&(r=i)}return r}function as(e,t,n,r){let i=is(e,n,r),a=is(e+t,n,r);return i!==null&&(a===null||Math.abs(i-e)<=Math.abs(a-(e+t)))?{start:i,guide:i}:a===null?{start:e,guide:null}:{start:a-t,guide:a}}function os(e,t,n,r){let i=null;for(let a of e)for(let e of[a.at+t,a.at+a.duration+t]){let t=is(e,n,r);if(t===null)continue;let a=t-e;(i===null||Math.abs(a)<Math.abs(i.correction))&&(i={correction:a,guide:t})}return i?{delta:t+i.correction,guide:i.guide}:{delta:t,guide:null}}function ss(e){let t=0;for(let n of e.tracks??[]){for(let e of n.clips??[])t=Math.max(t,(e.at||0)+(e.for||0));for(let e of n.overlays??[])t=Math.max(t,(e.at||0)+(e.for||0))}return t}function cs(e){let t=Math.max(0,e),n=Math.floor(t/60),r=Math.floor(t%60),i=Math.floor((t-Math.floor(t))*10);return`${String(n).padStart(2,`0`)}:${String(r).padStart(2,`0`)}.${i}`}function ls(e){switch(e){case`caption`:return`S`;case`text`:return`T`;case`graphics`:return`G`;case`audio`:return`A`;default:return`V`}}function us(e,t){let n=ls(e.kind),r=t.filter(t=>t.kind===e.kind).indexOf(e)+1;return`${n}${r>0?r:1}`}function ds(e){let t=[.1,.2,.5,1,2,5,10,15,30,60,120];for(let n of t)if(n*e>=46)return n;return t[t.length-1]}function fs(e){return _.useSyncExternalStore(e.subscribe,e.get)}function ps({store:e,pxPerSecond:t,onPointerDown:n}){let r=fs(e);return N.jsxs(`div`,{className:`nle-playhead-hit`,style:{transform:`translate3d(calc(var(--nle-head-w) + ${r*t}px), 0, 0)`},onPointerDown:n,title:`Drag playhead`,children:[N.jsx(`div`,{className:`nle-playhead-head`}),N.jsx(`div`,{className:`nle-playhead-bar`})]})}function ms({store:e}){let t=fs(e);return N.jsx(`span`,{className:`nle-timecode`,children:cs(t)})}function hs(e,t,n,r){if(e.stopPropagation(),n.disabled||e.button!==0)return;e.preventDefault();let i=e.clientX,a=e.clientY,o=!1,s=!1,c=0,l=null,u=10/Math.max(1,n.pxPerSecond),d=3/Math.max(1,n.pxPerSecond),f=()=>{window.removeEventListener(`keydown`,p,!0),window.removeEventListener(`pointermove`,m),window.removeEventListener(`pointerup`,h),window.removeEventListener(`pointercancel`,h),n.onGuide(null),n.onDropTarget(null)},p=e=>{e.key===`Escape`&&(e.preventDefault(),e.stopPropagation(),s=!0,f(),r.onDelta(0,null,null),n.onSharedDrag(null,null),r.onDone(0,null))},m=e=>{if(s)return;let f=e.clientX-i;if(!o&&Math.abs(f)<3&&Math.abs(e.clientY-a)<3)return;o=!0;let p=f/n.pxPerSecond,m=null,h=e.altKey||!n.snapEnabled;if(t===`move`&&r.group.length>1){let e=r.group,t=Math.min(...e.map(e=>e.at)),i=Math.max(-t,p);if(!h){let r=os(e.map(e=>({at:e.at,duration:e.duration})),i,n.snapTargetsFor(e.map(e=>e.id)),u),a=Math.max(-t,r.delta);m=a===r.delta?r.guide:null,i=a}p=i,n.onSharedDrag(r.id,p)}else if(t===`move`){let e=Math.max(0,r.at+p),t=e;if(!h){let i=as(e,r.duration,n.snapTargetsFor([r.id]),u);i.guide!==null&&(t=Math.max(0,i.start),m=i.guide)}p=t-r.at,t===0&&m!==null&&Math.abs(m)>1e-6&&(m=null),p=gn(p,-r.at,1/0)}else if(t===`head`){let e=gn(r.at+p,r.at+r.minDelta,r.at+r.maxDelta),t=h?null:is(e,n.snapTargetsFor([r.id]),u);t!==null&&(e=gn(t,r.at+r.minDelta,r.at+r.maxDelta),m=t),p=e-r.at}else{let e=gn(r.duration+p,hn,1/0),t=r.at+e,i=h?null:is(t,n.snapTargetsFor([r.id]),u);i!==null&&(t=Math.max(r.at+hn,i),e=t-r.at,m=i),p=e-r.duration,t-r.at<=.05+1e-6&&m!==null&&Math.abs(m-r.at)<d&&(m=null)}c=p;let g=t===`move`&&r.group.length===1?n.findDropTrack(e.clientX,e.clientY):null;l=g&&g.id!==void 0?g:null,n.onGuide(m),n.onDropTarget(l?.id??null),r.onDelta(p,l,m)},h=()=>{s||(f(),!o||Math.abs(c)<.002&&l===null?(n.onSharedDrag(null,null),r.onDelta(0,null,null),r.onDone(0,null)):r.onDone(c,l))};window.addEventListener(`keydown`,p,!0),window.addEventListener(`pointermove`,m),window.addEventListener(`pointerup`,h),window.addEventListener(`pointercancel`,h)}function gs({clip:e,track:t,callbacks:n,findDropTrack:r,groupMembers:i,sharedDrag:a,onContextMenu:o}){let{t:s}=z(),[c,l]=_.useState(null),u=t.locked===!0||n.disabled||!e.id,d=e.id??``,f=e.at||0,p=e.for||0,m=_n(e),h=e.in||0,g=(a,o)=>{if(a.metaKey||a.ctrlKey||a.shiftKey){a.stopPropagation(),a.preventDefault(),n.onSelect(!0);return}if(u){a.stopPropagation(),n.selected||n.onSelect(!1),n.onLocked?.(t.locked?s(`轨道已锁定（点轨道头 L 解锁）`):s(`当前正在写入，稍后再试`));return}n.selected||n.onSelect(!1);let c=o===`move`&&n.selected&&i.length>0?i:[{kind:`clip`,id:d,at:f,duration:p,trackId:t.id??``}],g=o===`head`?-Math.min(f,e.freeze?f:h/m):o===`tail`?-(p-hn):-f,_=o===`head`?p-hn:1/0;hs(a,o,{...n,findDropTrack:r},{id:d,at:f,duration:p,minDelta:g,maxDelta:_,group:c,onDelta:(e,t)=>{l({mode:o,delta:e,targetTrackId:t?.id??null})},onDone:(r,i)=>{let a=i!==null&&i.id!==t.id;if(Math.abs(r)<.002&&!a)l(null),n.onSharedDrag(null,null);else if(o===`move`){if(c.length>1){let e=[];for(let t of c){let n=Math.max(0,Math.round((t.at+r)*1e3)/1e3);t.kind===`clip`?e.push({op:`move_clip`,id:t.id,at:n}):e.push({op:`update_overlay`,id:t.id,at:n})}e.length>0?n.onApply(e,`move selection`).then(()=>{l(null),n.onSharedDrag(null,null)}):(l(null),n.onSharedDrag(null,null));return}let a=Math.max(0,f+r),o=i&&i.id&&i.id!==t.id?{op:`move_clip`,id:d,at:Math.round(a*1e3)/1e3,trackId:i.id}:function(e,t){return{op:`move_clip`,id:e.id,at:Math.max(0,ar(t))}}(e,a);o?n.onApply([o],i&&i.id&&i.id!==t.id?`move clip to track`:`move clip`).then(()=>{l(null),n.onSharedDrag(null,null)}):(l(null),n.onSharedDrag(null,null))}else{let t=vn(e,o===`head`?`head`:`tail`,r);t?n.onApply([t],`trim clip`).then(()=>l(null)):l(null)}}})},v=f*n.pxPerSecond,y=Math.max(8,p*n.pxPerSecond);if(c){if(c.mode===`move`)v+=c.delta*n.pxPerSecond;else if(c.mode===`head`){let e=gn(c.delta,-f,p-hn);v+=e*n.pxPerSecond,y=Math.max(8,y-e*n.pxPerSecond)}else y=Math.max(8,y+c.delta*n.pxPerSecond)}else n.selected&&a&&a.activeId!==d&&(v+=a.delta*n.pxPerSecond);let b=c&&c.mode!==`tail`?Math.max(0,f+c.delta):f,x=c&&c.mode===`tail`?f+p+c.delta:f+p,S=c&&c.mode===`move`?`${or(e)} · ${cs(b)}`:c?`${or(e)} · ${cs(b)}–${cs(x)}`:or(e);return N.jsxs(`div`,{className:`nle-block nle-clip ${(e.src||``).match(/\.(png|jpe?g|webp|gif|avif|bmp)$/i)?`is-image`:`is-video`} ${n.selected?`selected`:``} ${u?`locked`:``} ${c?`dragging`:``}`,style:{left:v,width:y},title:`${e.id??``} · ${e.src??``}
Drag to move · edges to trim · Ctrl/Cmd-click multi-select · Alt disables snap · Esc cancels`,"data-clip-id":d,draggable:!1,onDragStart:e=>e.preventDefault(),onPointerDown:e=>g(e,`move`),onContextMenu:e=>{e.preventDefault(),e.stopPropagation(),o(e)},onClick:e=>{e.stopPropagation()},children:[N.jsx(`span`,{className:`nle-block-label`,children:S}),N.jsx(`span`,{className:`nle-block-meta`,children:e.id}),!u&&N.jsxs(N.Fragment,{children:[N.jsx(`span`,{className:`nle-trim-handle left`,title:`trim head`,onPointerDown:e=>g(e,`head`)}),N.jsx(`span`,{className:`nle-trim-handle right`,title:`trim tail`,onPointerDown:e=>g(e,`tail`)})]})]})}function _s({overlay:e,track:t,callbacks:n,findDropTrack:r,groupMembers:i,sharedDrag:a,onContextMenu:o}){let{t:s}=z(),[c,l]=_.useState(null),u=t.locked===!0||n.disabled||!e.id,d=e.id??``,f=e.at||0,p=e.for||0,m=(a,o)=>{if(a.metaKey||a.ctrlKey||a.shiftKey){a.stopPropagation(),a.preventDefault(),n.onSelect(!0);return}if(u){a.stopPropagation(),n.selected||n.onSelect(!1),n.onLocked?.(t.locked?s(`轨道已锁定（点轨道头 L 解锁）`):s(`当前正在写入，稍后再试`));return}n.selected||n.onSelect(!1);let c=o===`move`&&n.selected&&i.length>0?i:[{kind:`overlay`,id:d,at:f,duration:p,trackId:t.id??``}],m=o===`head`?-f:o===`tail`?-(p-hn):-f,h=o===`head`?p-hn:1/0;hs(a,o,{...n,findDropTrack:r},{id:d,at:f,duration:p,minDelta:m,maxDelta:h,group:c,onDelta:(e,t)=>{l({mode:o,delta:e,targetTrackId:t?.id??null})},onDone:(r,i)=>{let a=i!==null&&i.id!==t.id;if(Math.abs(r)<.002&&!a)l(null),n.onSharedDrag(null,null);else if(o===`move`){if(c.length>1){let e=[];for(let t of c){let n=Math.max(0,Math.round((t.at+r)*1e3)/1e3);t.kind===`clip`?e.push({op:`move_clip`,id:t.id,at:n}):e.push({op:`update_overlay`,id:t.id,at:n})}e.length>0?n.onApply(e,`move selection`).then(()=>{l(null),n.onSharedDrag(null,null)}):(l(null),n.onSharedDrag(null,null));return}let a=Math.max(0,f+r);if(i&&i.id&&i.id!==t.id){let e={op:`update_overlay`,id:d,at:Math.round(a*1e3)/1e3};n.onApply([{op:`move_overlay`,id:d,trackId:i.id},e],`move overlay to track`).then(()=>{l(null),n.onSharedDrag(null,null)})}else{let t=Sn(e,a);t?n.onApply([t],`move overlay`).then(()=>{l(null),n.onSharedDrag(null,null)}):(l(null),n.onSharedDrag(null,null))}}else{let t=Cn(e,o===`head`?`head`:`tail`,r);t?n.onApply([t],`trim overlay`).then(()=>l(null)):l(null)}}})},h=f*n.pxPerSecond,g=Math.max(10,p*n.pxPerSecond);if(c){if(c.mode===`move`)h+=c.delta*n.pxPerSecond;else if(c.mode===`head`){let e=gn(c.delta,-f,p-hn);h+=e*n.pxPerSecond,g=Math.max(10,g-e*n.pxPerSecond)}else g=Math.max(10,g+c.delta*n.pxPerSecond)}else n.selected&&a&&a.activeId!==d&&(h+=a.delta*n.pxPerSecond);let v=c&&c.mode!==`tail`?Math.max(0,f+c.delta):f,y=f+p+(c&&c.mode===`tail`?c.delta:0),b=c?`${sr(e)} · ${cs(v)}${c.mode===`move`?``:`–`+cs(y)}`:sr(e);return N.jsxs(`div`,{className:`nle-block nle-overlay kind-${e.kind} ${n.selected?`selected`:``} ${u?`locked`:``} ${c?`dragging`:``}`,style:{left:h,width:g},title:`${e.id??``} · ${e.kind}
Drag to move · edges to trim · Ctrl/Cmd-click multi-select · Alt disables snap · Esc cancels`,"data-overlay-id":d,draggable:!1,onDragStart:e=>e.preventDefault(),onPointerDown:e=>m(e,`move`),onContextMenu:e=>{e.preventDefault(),e.stopPropagation(),o(e)},onClick:e=>{e.stopPropagation()},children:[N.jsxs(`span`,{className:`nle-block-label`,children:[e.kind===`shape`?`◆ `:e.kind===`motion`?`✦ `:e.kind===`media`?`▣ `:`T `,b]}),N.jsx(`span`,{className:`nle-block-meta`,children:e.id}),!u&&N.jsxs(N.Fragment,{children:[N.jsx(`span`,{className:`nle-trim-handle left`,onPointerDown:e=>m(e,`head`)}),N.jsx(`span`,{className:`nle-trim-handle right`,onPointerDown:e=>m(e,`tail`)})]})]})}function vs({doc:e,playheadStore:t,selections:n,onSelect:r,onSeek:i,onApply:a,disabled:o,playing:s,snap:c=!0}){let{t:l}=z(),[u,d]=_.useState(72),[f,p]=_.useState(`video`),[m,h]=_.useState(null),[g,v]=_.useState(null),[y,b]=_.useState(null),[x,S]=_.useState(null),[C,w]=_.useState(``),[T,E]=_.useState(null),D=_.useRef(null),O=_.useRef(null),k=_.useRef(null),A=_.useRef(u);A.current=u;let j=e.tracks??[],M=_.useMemo(()=>mn(e,n),[e,n]),P=ss(e),ee=Math.max(360,P*u+120),te=ds(u),F=_.useMemo(()=>{let e=[];for(let t=0;t<=P+.001;t+=te)e.push(Math.round(t*1e3)/1e3);return e},[P,te]),ne=_.useCallback(n=>{let r=new Set(n),i=[0,t.get()];for(let t of e.tracks??[]){for(let e of t.clips??[]){if(e.id&&r.has(e.id))continue;let t=e.at||0,n=t+(e.for||0);i.push(t,n)}for(let e of t.overlays??[]){if(e.id&&r.has(e.id))continue;let t=e.at||0,n=t+(e.for||0);i.push(t,n)}}return i},[e,t]),I=_.useCallback((t,n)=>{let r=(document.elementFromPoint(t,n)?.closest(`.nle-tl-row`))?.dataset.trackId;return r?(e.tracks??[]).find(e=>e.id===r)??null:null},[e]),L=_.useCallback((e,t,n)=>{let r=I(e,t);return!r||!r.id||r.id===n.id||r.locked||r.kind===`caption`||r.kind===`text`||r.kind===`graphics`||r.kind!==n.kind?null:r},[I]),re=_.useCallback((e,t,n,r)=>{let i=I(e,t);return!i||!i.id||i.id===n.id||i.locked||i.kind!==(r===`caption`?`caption`:r===`text`?`text`:`graphics`)?null:i},[I]),ie=_.useCallback((e,n)=>{if(e.button!==0)return;e.preventDefault(),e.stopPropagation();let r=O.current;if(!r)return;let a=r.getBoundingClientRect(),o=A.current,s=e.currentTarget;try{s.setPointerCapture(e.pointerId)}catch{}let l=e.clientX,u=t.get(),d=(e,t)=>{let r=gn(n===`relative`?u+(e-l)/o:(e-a.left)/o,0,P);if(!t&&c){let e=is(r,ne([]),8/o);e!==null&&(r=gn(e,0,P)),h(e)}else h(null);return r};i(n===`absolute`?d(e.clientX,e.altKey):u);let f=e=>i(d(e.clientX,e.altKey)),p=()=>{s.removeEventListener(`pointermove`,f),s.removeEventListener(`pointerup`,p),s.removeEventListener(`pointercancel`,p),h(null)};s.addEventListener(`pointermove`,f),s.addEventListener(`pointerup`,p),s.addEventListener(`pointercancel`,p)},[i,t,c,ne,P]);_.useEffect(()=>{let e=k.current;if(!e)return;let t=t=>{if(t.ctrlKey||t.metaKey){t.preventDefault();let n=A.current,r=gn(n*(t.deltaY<0?1.12:1/1.12),20,240);if(Math.abs(r-n)<.01)return;let i=O.current?.getBoundingClientRect(),a=i?Math.max(0,(t.clientX-i.left)/n):0,o=e.scrollLeft+a*(r-n);d(r),window.requestAnimationFrame(()=>{e.scrollLeft=Math.max(0,o)})}else t.shiftKey&&(t.preventDefault(),e.scrollLeft+=t.deltaY)};return e.addEventListener(`wheel`,t,{passive:!1}),()=>e.removeEventListener(`wheel`,t)},[]),_.useEffect(()=>{if(!x)return;let e=e=>{e.target?.closest(`.nle-context-menu`)||S(null)},t=e=>{e.key===`Escape`&&S(null)};return window.addEventListener(`pointerdown`,e,!0),window.addEventListener(`keydown`,t,!0),()=>{window.removeEventListener(`pointerdown`,e,!0),window.removeEventListener(`keydown`,t,!0)}},[x]);let R=_.useCallback(()=>{let e=k.current;if(!e)return;let t=gn(Math.max(200,e.clientWidth-180)/Math.max(P,.5),20,240);d(Math.round(t)),window.requestAnimationFrame(()=>{e.scrollLeft=0})},[P]);_.useEffect(()=>{if(!s)return;let e=k.current,n=O.current;if(!e||!n)return;let r=null,i=0,a=()=>{r=e.getBoundingClientRect(),i=n.getBoundingClientRect().left-r.left+e.scrollLeft};a();let o=new ResizeObserver(a);o.observe(e);let c=()=>{if(!r)return;let n=r.left+i-e.scrollLeft+t.get()*A.current,a=r.left+150,o=Math.min(220,Math.max(60,(r.right-a)*.12));(n>r.right-o||n<a)&&(e.scrollLeft=Math.max(0,e.scrollLeft+n-(a+o)))};c();let l=t.subscribe(c);return()=>{l(),o.disconnect()}},[s,t]);let ae=_.useCallback(e=>{w(e),D.current&&window.clearTimeout(D.current),D.current=window.setTimeout(()=>w(``),2800)},[]),oe=_.useCallback((e,t)=>e.id??`${e.kind}-${t+1}`,[]),se=_.useCallback((e,t,n)=>{if(e.button!==0||e.target?.closest(`button,input,select,textarea`))return;e.preventDefault(),e.stopPropagation(),r({kind:`track`,id:oe(t,n)},`replace`);let i=e.clientY,o=!1,s=n,c=e=>{if(!o&&Math.abs(e.clientY-i)<4)return;o=!0;let r=(document.elementFromPoint(e.clientX,e.clientY)?.closest(`.nle-tl-row`))?.dataset.trackId;if(!r)return;let a=j.findIndex((e,t)=>oe(e,t)===r);a>=0&&a!==s&&(s=a,E({trackId:oe(t,n),from:n,to:a}))},l=()=>{window.removeEventListener(`pointermove`,c),window.removeEventListener(`pointerup`,d),window.removeEventListener(`pointercancel`,d),window.removeEventListener(`keydown`,u,!0),E(null)},u=e=>{e.key===`Escape`&&(e.preventDefault(),o=!1,l())},d=()=>{l(),o&&s!==n&&t.id&&a([rr(t.id,s)],`move track`)};window.addEventListener(`pointermove`,c),window.addEventListener(`pointerup`,d),window.addEventListener(`pointercancel`,d),window.addEventListener(`keydown`,u,!0)},[a,r,oe,j]),ce=(e,t)=>{let n=tr(e,t);n&&a([n],`update track`)},B=(e,t)=>{if(!e.id)return;let n=j.indexOf(e)+t;n<0||n>=j.length||a([rr(e.id,n)],`move track`)},V=e=>{e.id&&(((e.clips?.length??0)>0||(e.overlays?.length??0)>0)&&!window.confirm(l(`删除轨道 {label}（{id}）以及轨道上的全部内容？`,{label:us(e,j),id:e.id}))||a([ir(e.id)],`remove track`))};return N.jsxs(`div`,{className:`nle-timeline`,children:[N.jsxs(`div`,{className:`nle-tl-toolbar`,children:[N.jsx(ms,{store:t}),N.jsxs(`span`,{className:`muted`,children:[`/ `,cs(P)]}),N.jsx(`span`,{className:`nle-tl-divider`}),N.jsxs(`label`,{className:`nle-inline`,children:[l(`缩放`),N.jsx(`input`,{type:`range`,min:24,max:220,step:4,value:u,onChange:e=>d(Number(e.target.value)),style:{width:110}})]}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:R,title:l(`让时间线适应宽度`),children:l(`适应`)}),N.jsx(`span`,{className:`nle-tl-divider`}),N.jsxs(`select`,{value:f,onChange:e=>p(e.target.value),style:{width:`auto`},children:[N.jsx(`option`,{value:`video`,children:l(`视频轨`)}),N.jsx(`option`,{value:`audio`,children:l(`音频轨`)}),N.jsx(`option`,{value:`caption`,children:l(`字幕轨`)}),N.jsx(`option`,{value:`text`,children:l(`文字轨`)}),N.jsx(`option`,{value:`graphics`,children:l(`图形轨`)})]}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:o,onClick:()=>void a([nr(f)],`add track`),children:l(`＋ 轨道`)}),C?N.jsx(`span`,{className:`nle-lock-hint`,role:`status`,children:C}):N.jsx(`span`,{className:`nle-tl-hint muted`,children:l(`拖动块移动 · 拖两端裁剪 · 上下拖到兼容轨 · 拖轨道头排序 · 点/拖标尺定位 · Ctrl+滚轮缩放 · Alt 取消吸附 · Esc 取消拖动`)})]}),N.jsx(`div`,{className:`nle-tl-scroll`,ref:k,children:N.jsxs(`div`,{className:`nle-tl-inner`,style:{width:`calc(var(--nle-head-w) + ${ee}px)`},onPointerDown:()=>r(null,`replace`),children:[N.jsxs(`div`,{className:`nle-tl-ruler-row`,children:[N.jsx(`div`,{className:`nle-tl-corner`,children:l(`轨道`)}),N.jsx(`div`,{className:`nle-tl-ruler`,ref:O,style:{width:ee},onPointerDown:e=>ie(e,`absolute`),children:F.map(e=>N.jsx(`div`,{className:`nle-tick`,style:{left:e*u},children:N.jsx(`span`,{children:cs(e)})},e))})]}),j.map((e,t)=>{let i=e.id??`${e.kind}-${t+1}`,s=us(e,j),l=n.some(e=>e.kind===`track`&&e.id===i),d=e.kind===`audio`,f=e.kind===`video`||e.kind===`image`;return N.jsxs(`div`,{className:`nle-tl-row ${T&&T.to===t&&T.from!==t?`is-track-drop-target`:``}`,"data-track-id":i,children:[N.jsxs(`div`,{className:`nle-track-head ${l?`selected`:``} ${e.hidden?`is-hidden`:``} ${T?.from===t?`is-dragging`:``}`,onPointerDown:n=>se(n,e,t),onClick:e=>{e.stopPropagation()},children:[N.jsxs(`div`,{className:`nle-track-title`,children:[N.jsx(`span`,{className:`nle-track-badge kind-${e.kind}`,children:s}),N.jsx(`span`,{className:`nle-track-kind`,children:e.kind}),e.language&&N.jsx(`span`,{className:`badge`,children:e.language})]}),N.jsxs(`div`,{className:`nle-track-actions`,children:[!d&&N.jsx(`button`,{type:`button`,className:`sm ${e.hidden?`active`:``}`,title:e.hidden?`show track`:`hide track`,onClick:t=>{t.stopPropagation(),ce(e,{hidden:!e.hidden})},children:e.hidden?`H`:`V`}),N.jsx(`button`,{type:`button`,className:`sm ${e.locked?`active`:``}`,title:e.locked?`unlock track`:`lock track`,onClick:t=>{t.stopPropagation(),ce(e,{locked:!e.locked})},children:`L`}),(d||f)&&N.jsxs(N.Fragment,{children:[N.jsx(`button`,{type:`button`,className:`sm ${e.muted?`active`:``}`,title:`mute track`,onClick:t=>{t.stopPropagation(),ce(e,{muted:!e.muted})},children:`M`}),N.jsx(`button`,{type:`button`,className:`sm ${e.solo?`active`:``}`,title:`solo track`,onClick:t=>{t.stopPropagation(),ce(e,{solo:!e.solo})},children:`S`})]}),N.jsx(`button`,{type:`button`,className:`sm`,title:`move track up`,disabled:t===0,onClick:t=>{t.stopPropagation(),B(e,-1)},children:`↑`}),N.jsx(`button`,{type:`button`,className:`sm`,title:`move track down`,disabled:t===j.length-1,onClick:t=>{t.stopPropagation(),B(e,1)},children:`↓`}),N.jsx(`button`,{type:`button`,className:`sm danger`,title:`delete track`,onClick:t=>{t.stopPropagation(),V(e)},children:`×`})]})]}),N.jsxs(`div`,{className:`nle-tl-lane kind-${e.kind} ${e.hidden?`is-hidden`:``} ${g===i?`is-drop-target`:``}`,style:{width:ee},children:[(e.clips??[]).map((t,s)=>N.jsx(gs,{clip:t,track:e,findDropTrack:(t,n)=>L(t,n,e),groupMembers:M,sharedDrag:y,onContextMenu:e=>S({x:e.clientX,y:e.clientY,kind:`clip`,id:t.id??``,trackId:i}),callbacks:{pxPerSecond:u,selected:n.some(e=>e.kind===`clip`&&e.id===t.id),disabled:o===!0,snapEnabled:c,snapTargetsFor:ne,onGuide:h,onDropTarget:v,onSharedDrag:(e,t)=>{b(e&&t!==null?{activeId:e,delta:t}:null)},findDropTrack:(t,n)=>L(t,n,e),onLocked:ae,onSelect:(e=!1)=>{if(!t.id)return;let a={kind:`clip`,id:t.id,trackId:i},o=n.some(e=>e.kind===`clip`&&e.id===t.id);e?r(a,`toggle`):o||r(a,`replace`)},onApply:a}},t.id??`clip-${i}-${s}`)),(e.overlays??[]).map((t,s)=>N.jsx(_s,{overlay:t,track:e,findDropTrack:(n,r)=>re(n,r,e,t.kind),groupMembers:M,sharedDrag:y,onContextMenu:e=>S({x:e.clientX,y:e.clientY,kind:`overlay`,id:t.id??``,trackId:i}),callbacks:{pxPerSecond:u,selected:n.some(e=>e.kind===`overlay`&&e.id===t.id),disabled:o===!0,snapEnabled:c,snapTargetsFor:ne,onGuide:h,onDropTarget:v,onSharedDrag:(e,t)=>{b(e&&t!==null?{activeId:e,delta:t}:null)},findDropTrack:(n,r)=>re(n,r,e,t.kind),onLocked:ae,onSelect:(e=!1)=>{if(!t.id)return;let a={kind:`overlay`,id:t.id,trackId:i},o=n.some(e=>e.kind===`overlay`&&e.id===t.id);e?r(a,`toggle`):o||r(a,`replace`)},onApply:a}},t.id??`ov-${i}-${s}`))]})]},i)}),j.length===0&&N.jsx(`div`,{className:`nle-tl-empty muted`,children:`No tracks yet — add a video track to start.`}),m!==null&&N.jsx(`div`,{className:`nle-snap-guide`,style:{left:`calc(var(--nle-head-w) + ${m*u}px)`},"aria-hidden":!0}),N.jsx(ps,{store:t,pxPerSecond:u,onPointerDown:e=>ie(e,`relative`)})]})}),x&&(()=>{let n=t.get(),r=x.kind===`clip`?(e.tracks??[]).flatMap(e=>e.clips??[]).find(e=>e.id===x.id):void 0,i=x.kind===`overlay`?(e.tracks??[]).flatMap(e=>e.overlays??[]).find(e=>e.id===x.id):void 0,o=r?.at??i?.at??0,s=o+(r?.for??i?.for??0),c=n>o+.001&&n<s-.001,u=()=>S(null),d=()=>{if(u(),!c)return;let e=r?vn(r,`head`,n-o):i?Cn(i,`head`,n-o):null;e&&a([e],`trim to playhead`)},f=()=>{if(u(),!c)return;let e=r?vn(r,`tail`,n-s):i?Cn(i,`tail`,n-s):null;e&&a([e],`trim to playhead`)};return N.jsxs(`div`,{className:`nle-context-menu`,style:{left:Math.min(x.x,window.innerWidth-190),top:Math.min(x.y,window.innerHeight-220)},onPointerDown:e=>e.stopPropagation(),children:[r&&N.jsxs(N.Fragment,{children:[N.jsx(`button`,{type:`button`,disabled:!c,onClick:()=>{u();let e=r?yn(r,n):null;e&&a([e],`split at playhead`)},children:l(`在播放头处分割`)}),N.jsx(`button`,{type:`button`,disabled:!c,onClick:d,children:l(`入点裁到播放头`)}),N.jsx(`button`,{type:`button`,disabled:!c,onClick:f,children:l(`出点裁到播放头`)}),N.jsx(`button`,{type:`button`,onClick:()=>{u();let e=r?xn(r):null;e&&a([e],`duplicate clip`)},children:l(`复制一份`)})]}),i&&N.jsxs(N.Fragment,{children:[N.jsx(`button`,{type:`button`,disabled:!c,onClick:d,children:l(`入点裁到播放头`)}),N.jsx(`button`,{type:`button`,disabled:!c,onClick:f,children:l(`出点裁到播放头`)})]}),N.jsx(`button`,{type:`button`,className:`danger`,onClick:()=>{u();let e=r?bn(r):i?wn(i):null;e&&a([e],r?`remove clip`:`remove overlay`)},children:l(`删除`)})]})})()]})}var ys=e=>encodeURIComponent(e),bs=new Map;function xs(e,t){let[n,r]=_.useState(null),[i,a]=_.useState(!1),[o,s]=_.useState(!1),[c,l]=_.useState(``),[u,d]=_.useState(``),f=bs.get(e.trim()),[p,m]=_.useState(()=>f?.undo??[]),[h,g]=_.useState(()=>f?.redo??[]),v=_.useRef(null);v.current=n;let b=_.useRef(!1);b.current=o;let S=_.useRef(e);S.current=e;let w=_.useRef(``),T=_.useRef(0),E=_.useRef(t);E.current=t;let D=_.useRef(!1),O=_.useCallback(async(e,t={})=>{let n=++T.current,i=e.trim();if(!i)r(null),v.current=null,m([]),g([]),l(``),d(``),a(!1),D.current=!1;else{a(!0);try{let e=await x(`/api/timeline/doc?path=`+ys(i));if(n!==T.current)return;let a=v.current;if(t.adoptExternal&&a&&e.revision!==a.revision){if(!t.forceAdopt&&(b.current||E.current?.())){D.current=!0,d(`时间线有外部修改，完成当前操作后同步（可撤销）。`),l(``);return}m(e=>[...e.slice(-49),a.doc]),g([]),r(e),v.current=e,l(``),d(t.notice??`已同步外部修改（可撤销）。`),D.current=!1;return}if(!a){let t=bs.get(i);t&&t.revision!==e.revision?t.doc?(m([...t.undo.slice(-49),t.doc]),g([])):(m([]),g([])):t&&(m(t.undo),g(t.redo))}r(e),v.current=e,l(``),t.notice&&d(t.notice),t.adoptExternal&&(D.current=!1)}catch(e){if(n!==T.current)return;r(null),v.current=null,l(e instanceof Error?e.message:String(e))}finally{n===T.current&&a(!1)}}},[]);_.useEffect(()=>{if(w.current===e)return;w.current=e,D.current=!1,r(null),v.current=null;let t=bs.get(e.trim());m(t?.undo??[]),g(t?.redo??[]),d(``),l(``),O(e)},[e,O]);let k=_.useCallback(e=>{w.current=e,D.current=!1,r(null),v.current=null;let t=bs.get(e.trim());m(t?.undo??[]),g(t?.redo??[]),d(``),T.current+=1,O(e)},[O]),A=_.useCallback(async e=>{let t=S.current;t.trim()&&(e?.external&&(D.current=!0),await O(t,{adoptExternal:!0}))},[O]);_.useEffect(()=>{let e=()=>{if(!D.current)return;let e=S.current.trim();!e||b.current||E.current?.()||O(e,{adoptExternal:!0})};window.addEventListener(`pointerup`,e,!0),window.addEventListener(`pointercancel`,e,!0),window.addEventListener(`focusout`,e,!0);let t=window.setInterval(e,700);return()=>{window.removeEventListener(`pointerup`,e,!0),window.removeEventListener(`pointercancel`,e,!0),window.removeEventListener(`focusout`,e,!0),window.clearInterval(t)}},[O]);let j=_.useCallback(async e=>{let t=v.current,n=S.current.trim();if(!t||!n||e.length===0||b.current)return null;b.current=!0,s(!0),l(``);let i=t.doc;try{let a=await C(`/api/timeline/apply`,{path:n,ops:e,expected_revision:t.revision}),o=a.doc?{ok:!0,path:a.path||t.path,dir:t.dir,revision:a.revision,warnings:t.warnings,doc:a.doc}:await x(`/api/timeline/doc?path=`+ys(n));return S.current.trim()===n&&(r(o),v.current=o,m(e=>[...e.slice(-99),i]),g([]),d(``)),a}catch(e){throw e instanceof y&&e.status===409?(await O(n,{adoptExternal:!0,forceAdopt:!0}),l(`时间线已被外部修改，已同步（可撤销）；请重新执行刚才的操作。`)):l(e instanceof Error?e.message:String(e)),e}finally{b.current=!1,s(!1)}},[O]),M=_.useCallback(async e=>{let t=v.current,n=S.current.trim();if(!t||!n||b.current)return!1;b.current=!0,s(!0),l(``);try{let i=await C(`/api/timeline/restore`,{path:n,doc:e}),a=i.doc?{ok:!0,path:i.path||t.path,dir:t.dir,revision:i.revision,warnings:t.warnings,doc:i.doc}:await x(`/api/timeline/doc?path=`+ys(n));return S.current.trim()===n&&(r(a),v.current=a),!0}catch(e){throw l(e instanceof Error?e.message:String(e)),e}finally{b.current=!1,s(!1)}},[]),N=_.useCallback(async()=>{let e=v.current;if(!e||p.length===0||b.current)return!1;let t=p[p.length-1],n=e.doc;return await M(t)?(m(e=>e.slice(0,-1)),g(e=>[...e.slice(-99),n]),d(`已撤销。`),!0):!1},[p,M]),P=_.useCallback(async()=>{let e=v.current;if(!e||h.length===0||b.current)return!1;let t=h[h.length-1],n=e.doc;return await M(t)?(g(e=>e.slice(0,-1)),m(e=>[...e.slice(-99),n]),d(`已重做。`),!0):!1},[h,M]);_.useEffect(()=>{let t=e.trim();t&&n&&bs.set(t,{undo:p,redo:h,revision:n.revision,doc:n.doc})},[e,p,h,n]),_.useEffect(()=>{let t=e.trim();if(!t)return;let n=async()=>{if(b.current||document.visibilityState===`hidden`)return;let e=v.current;if(e)try{let n=await x(`/api/timeline/revision?path=`+ys(t));typeof n.revision==`number`&&n.revision!==e.revision&&await O(t,{adoptExternal:!0})}catch{}},r=window.setInterval(()=>void n(),2500);return()=>window.clearInterval(r)},[e,O]);let ee=_.useCallback(()=>d(``),[]),te=_.useCallback(e=>e instanceof y&&e.status===409,[]);return{data:n,doc:n?.doc??null,revision:n?.revision??0,loading:i,busy:o,error:c,notice:u,canUndo:p.length>0&&!o,canRedo:h.length>0&&!o,setPath:k,refresh:A,applyOps:j,undo:N,redo:P,clearNotice:ee,isExternalChange:te}}({subtle:{label:`轻微`,settings:{threshold:-35,reduction:.4,attack:.15,release:.5,holdTime:.2}},moderate:{label:`适中`,settings:{threshold:-30,reduction:.6,attack:.1,release:.3,holdTime:.2}},aggressive:{label:`强力`,settings:{threshold:-25,reduction:.8,attack:.05,release:.2,holdTime:.2}},podcast:{label:`播客`,settings:{threshold:-28,reduction:.75,attack:.08,release:.4,holdTime:.3}}}).moderate.settings;function Ss(e,t){if(!e||e.length===0)return 1;if(t<=e[0].time)return e[0].value;for(let n=1;n<e.length;n+=1){let r=e[n-1],i=e[n];if(t<=i.time){let e=i.time-r.time;return e<=0?i.value:r.value+(i.value-r.value)*(t-r.time)/e}}return e[e.length-1].value}var Cs=e=>e===`caption`||e===`text`||e===`graphics`,ws=new Set([`red`,`orange`,`yellow`,`green`,`cyan`,`blue`,`purple`,`pink`,`magenta`,`black`,`white`]),Ts=e=>typeof e==`string`&&ws.has(e),Es=new Set(Object.keys({linear:{label:`匀速`},"ease-in":{label:`缓入`},"ease-out":{label:`缓出`},"ease-in-out":{label:`缓入缓出`}})),ec=e=>typeof e==`string`&&Es.has(e);function tc(e,t){let n=Math.min(1,Math.max(0,t));switch(e){case`ease-in`:return n*n;case`ease-out`:return 1-(1-n)*(1-n);case`ease-in-out`:return n<.5?2*n*n:1-(-2*n+2)**2/2;default:return n}}var nc={x:0,y:0,scale:1,rotation:0,radius:0},rc={crossfade:{label:`交叉淡化`},"dip-black":{label:`淡入黑场`},"dip-white":{label:`淡入白场`},"wipe-left":{label:`擦除`},"slide-left":{label:`滑动`},zoom:{label:`缩放`}},ic=new Set([`crossfade`,`wipe-left`,`slide-left`,`zoom`]),ac=e=>ic.has(e);function oc(e,t){let n=Math.min(1,Math.max(0,t));switch(e){case`crossfade`:return{opacity:n,scale:1,wipe:1,slide:0};case`wipe-left`:return{opacity:1,scale:1,wipe:n,slide:0};case`slide-left`:return{opacity:1,scale:1,wipe:1,slide:1-n};case`zoom`:return{opacity:n,scale:.85+.15*n,wipe:1,slide:0};default:return{opacity:1,scale:1,wipe:1,slide:0}}}var sc=new Set(Object.keys(rc)),cc=new Set(Object.keys({crossfade:{label:`交叉淡化`}})),lc=e=>e===`add`||e===`subtract`||e===`intersect`,uc={width:1920,height:1080,frameRate:30};function dc(e,t=uc.frameRate){let n=Number(e);return!Number.isFinite(n)||n<=0?t:Math.min(240,Math.max(1,n))}var fc=.05,pc=.1,mc=e=>Math.min(100,Math.max(pc,e.speed??1));function hc(e,t){if(e.freeze)return Math.max(0,e.in);let n=mc(e),r=e.duration*n,i=Math.min(e.duration,Math.max(0,t)),a=e.in+i*n;return Math.min(e.in+r-.001,Math.max(e.in,a))}var gc=e=>`${e}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2,6)}`,_c=(e,t=uc)=>({schemaVersion:3,revision:0,name:e,settings:t,tracks:[{id:`video-1`,kind:`video`,clips:[],items:[]}]}),vc=e=>e.clips.reduce((e,t)=>Math.max(e,t.start+t.duration),e.items.reduce((e,t)=>Math.max(e,t.start+t.duration),0)),yc=e=>e.tracks.reduce((e,t)=>Math.max(e,vc(t)),0),bc=e=>e.tracks.flatMap(e=>e.items);function xc(e,t){return t.muted||t.kind===`audio`&&t.hidden?!1:!e.tracks.some(e=>e.solo)||t.solo===!0}var Sc=(e,t=0,n=1)=>Math.min(n,Math.max(t,Number.isFinite(e)?e:0)),Cc=[{x:.5,y:0},{x:1,y:.38},{x:.82,y:1},{x:.18,y:1},{x:0,y:.38}];function wc(e){if(!Array.isArray(e))return;let t=[];for(let n of e){if(!n||typeof n!=`object`)continue;let e=n,r=Number(e.x),i=Number(e.y);Number.isFinite(r)&&Number.isFinite(i)&&t.push({x:Sc(r),y:Sc(i)})}return t.length>=3?t:void 0}function Tc(e,t){if(!Array.isArray(e))return;let n=new Map;for(let r of e){if(!r||typeof r!=`object`)continue;let e=r,i=Number(e.time);if(!Number.isFinite(i)||i<0)continue;let a=Sc(Number(e.width)||.5,.02,1),o=Sc(Number(e.height)||.5,.02,1),s=Sc(Number(e.x)||0,0,1-a),c=Sc(Number(e.y)||0,0,1-o),l=Number(e.opacity),u=Math.min(t,i),d={time:u,x:s,y:c,width:a,height:o,...Number.isFinite(l)?{opacity:Sc(l)}:{},...ec(e.easing)?{easing:e.easing}:{}};n.set(Number(u.toFixed(6)),d)}return n.size>0?[...n.values()].sort((e,t)=>e.time-t.time):void 0}function Ec(e,t,n=1/0){let r=typeof e.clipId==`string`?e.clipId:``;if(!r)return null;let i=e.shape===`ellipse`||e.shape===`polygon`?e.shape:`rectangle`,a=Sc(Number(e.width)||.5,.02,1),o=Sc(Number(e.height)||.5,.02,1),s=i===`polygon`?wc(e.points)??[...Cc]:void 0,c=Number(e.x),l=Number(e.y),u=Tc(e.keyframes,n),d=lc(e.combine)?e.combine:e.inverted===!0?`subtract`:`add`;return{id:typeof e.id==`string`&&e.id?e.id:`mask-${t+1}`,clipId:r,shape:i,x:Sc(Number.isFinite(c)?c:(1-a)/2,0,1-a),y:Sc(Number.isFinite(l)?l:(1-o)/2,0,1-o),width:a,height:o,...s?{points:s}:{},feather:Sc(Number(e.feather)||0,0,200),expansion:Math.min(200,Math.max(-200,Number(e.expansion)||0)),combine:d,inverted:d===`subtract`,opacity:Sc(Number(e.opacity??1)),...u?{keyframes:u}:{}}}var el=e=>e.masks??[],tl=(e,t)=>el(e).filter(e=>e.clipId===t);function nl(e,t){let n=e.keyframes;if(!n||n.length===0)return e;let{keyframes:r,...i}=e,a=Math.max(0,t),o=n[0],s=n[n.length-1];if(a<=o.time)return{...i,x:o.x,y:o.y,width:o.width,height:o.height,opacity:o.opacity??1};if(a>=s.time)return{...i,x:s.x,y:s.y,width:s.width,height:s.height,opacity:s.opacity??1};let c=o,l=s;for(let e=1;e<n.length;e+=1)if(n[e].time>=a){c=n[e-1],l=n[e];break}let u=l.time-c.time,d=tc(l.easing,u>0?(a-c.time)/u:0),f=(e,t)=>e+(t-e)*d;return{...i,x:f(c.x,l.x),y:f(c.y,l.y),width:f(c.width,l.width),height:f(c.height,l.height),opacity:f(c.opacity??1,l.opacity??1)}}var rl=e=>{if(!e||typeof e!=`object`)return;let t=e,n=Math.max(0,Number(t.fadeIn)||0),r=Math.max(0,Number(t.fadeOut)||0);return n>0||r>0?{fadeIn:n,fadeOut:r}:void 0},il=e=>{if(!Array.isArray(e))return;let t=[];for(let n of e){if(!n||typeof n!=`object`)continue;let e=n,r=Number(e.time),i=Number(e.value);!Number.isFinite(r)||!Number.isFinite(i)||r<0||t.push({time:r,value:Math.min(1,Math.max(0,i))})}return t.sort((e,t)=>e.time-t.time),t.length>0?t:void 0},al=e=>{let t=e&&typeof e==`object`?e:{},n=e=>{let n=Number(t[e]);return Number.isFinite(n)?n:nc[e]};return{x:Math.min(1,Math.max(-1,n(`x`))),y:Math.min(1,Math.max(-1,n(`y`))),scale:Math.min(4,Math.max(.05,n(`scale`))),rotation:Math.min(360,Math.max(-360,n(`rotation`))),radius:Math.min(.5,Math.max(0,n(`radius`))),...t.flipX===!0?{flipX:!0}:{}}},ol=e=>e.x===0&&e.y===0&&e.scale===1&&e.rotation===0&&e.radius===0&&e.flipX!==!0,sl=e=>{if(!e||typeof e!=`object`)return;let t=al(e);return ol(t)?void 0:t},cl=e=>{if(!e||typeof e!=`object`)return;let t=e,n=(e,n)=>{let r=Number(t[e]);return Number.isFinite(r)?r:n},r=Math.min(1,Math.max(.02,n(`w`,1))),i=Math.min(1,Math.max(.02,n(`h`,1))),a=Math.min(1-r,Math.max(0,n(`x`,0))),o=Math.min(1-i,Math.max(0,n(`y`,0)));if(a!==0||o!==0||r!==1||i!==1)return{x:a,y:o,w:r,h:i}},ll=(e,t)=>{if(!Array.isArray(e))return;let n=new Map;for(let r of e){if(!r||typeof r!=`object`)continue;let e=r,i=Number(e.time);if(!Number.isFinite(i))continue;let a=Math.min(Math.max(0,i),Math.max(0,t));n.set(a,{time:a,transform:al(e.transform),...Number.isFinite(Number(e.opacity))&&e.opacity!==void 0?{opacity:Math.min(1,Math.max(0,Number(e.opacity)))}:{},...ec(e.easing)&&e.easing!==`linear`?{easing:e.easing}:{}})}let r=[...n.values()].sort((e,t)=>e.time-t.time);return r.length?r:void 0},ul=e=>{if(!e||typeof e!=`object`)return;let t=e;if(typeof t.kind!=`string`||!sc.has(t.kind))return;let n=Number(t.duration);if(!(!Number.isFinite(n)||n<=0))return{kind:t.kind,duration:Math.min(5,Math.max(.05,n))}},dl=e=>{if(!e||typeof e!=`object`)return;let t=e;if(typeof t.kind!=`string`||!cc.has(t.kind))return;let n=Number(t.duration);if(!(!Number.isFinite(n)||n<=0))return{kind:t.kind,duration:Math.max(.05,n)}},fl=e=>{if(!e||typeof e!=`object`)return;let t=e;if(typeof t.sourceTrackId!=`string`||!t.sourceTrackId.trim())return;let n=(e,n)=>{let r=Number(t[e]);return Number.isFinite(r)?r:n};return{sourceTrackId:t.sourceTrackId.trim(),threshold:Math.min(0,Math.max(-60,n(`threshold`,-30))),reduction:Math.min(1,Math.max(0,n(`reduction`,.6))),attack:Math.max(.01,n(`attack`,.1)),release:Math.max(.01,n(`release`,.3)),holdTime:Math.max(0,n(`holdTime`,.2))}},pl=e=>ii(e)&&e!==`normal`?e:void 0,ml=(e,t)=>{if(!Array.isArray(e))return;let n=new Set,r=[];for(let i of e){if(typeof i!=`string`)continue;let e=i.trim();e&&e!==t&&!n.has(e)&&(n.add(e),r.push(e))}return r.length>0?r:void 0},hl=e=>{if(!Array.isArray(e))return;let t=new Set,n=[];for(let r of e){if(!r||typeof r!=`object`)continue;let e=r,i=Number(e.time);if(!Number.isFinite(i)||i<0)continue;let a=Number(e.duration),o=typeof e.name==`string`&&e.name.trim()?e.name.trim():void 0,s=typeof e.comment==`string`&&e.comment.trim()?e.comment.trim():void 0,c=Ts(e.color)?e.color:void 0,l=typeof e.id==`string`&&e.id.trim()?e.id.trim():`cm-${n.length+1}`;for(;t.has(l);)l=`${l}-${n.length+1}`;t.add(l),n.push({id:l,time:i,...Number.isFinite(a)&&a>0?{duration:a}:{},...o?{name:o}:{},...s?{comment:s}:{},...c?{color:c}:{}})}return n.length>0?n.sort((e,t)=>e.time-t.time):void 0},gl=e=>{if(!e||typeof e!=`object`||Array.isArray(e))return;let t=e,n=typeof t.prompt==`string`&&t.prompt.trim()?t.prompt.trim():void 0,r=typeof t.model==`string`&&t.model.trim()?t.model.trim():void 0,i;if(t.params&&typeof t.params==`object`&&!Array.isArray(t.params))try{let e=JSON.parse(JSON.stringify(t.params));if(e&&typeof e==`object`&&!Array.isArray(e)){let t=e;Object.keys(t).length>0&&(i=t)}}catch{}let a=Array.isArray(t.references)?[...new Set(t.references.filter(e=>typeof e==`string`).map(e=>e.trim()).filter(e=>e.length>0))]:void 0,o={...n?{prompt:n}:{},...r?{model:r}:{},...i?{params:i}:{},...a&&a.length>0?{references:a}:{}};return Object.keys(o).length>0?o:void 0},_l=(e,t)=>{let n=_c(t);if(!e||typeof e!=`object`)return n;let r=e,i=typeof r.name==`string`&&r.name.trim()?r.name:t,a=r.settings??{},o=rl(a.masterFade),s={width:Number(a.width)>0?Number(a.width):uc.width,height:Number(a.height)>0?Number(a.height):uc.height,frameRate:dc(a.frameRate),...o?{masterFade:o}:{}},c=[];if(Array.isArray(r.tracks))for(let[e,t]of r.tracks.entries()){let n=t.kind===`audio`?`audio`:t.kind===`caption`?`caption`:t.kind===`text`?`text`:t.kind===`graphics`?`graphics`:`video`,r=!Cs(n)&&Array.isArray(t.clips)?t.clips.map(e=>{let t=Math.max(fc,Number(e.duration)||0),n=ll(e.keyframes,t),r=typeof e.src==`string`?e.src:``,i=ml(e.takes,r),a=hl(e.markers),o=pl(e.blendMode),s=gl(e.generation);return{id:typeof e.id==`string`?e.id:gc(`clip`),src:r,start:Math.max(0,Number(e.start)||0),in:Math.max(0,Number(e.in)||0),duration:t,...i?{takes:i}:{},...a?{markers:a}:{},...o?{blendMode:o}:{},...s?{generation:s}:{},...Number.isFinite(Number(e.speed))&&Math.min(100,Math.max(.1,Number(e.speed)))!==1?{speed:Math.min(100,Math.max(pc,Number(e.speed)))}:{},...Number.isFinite(Number(e.volume))?{volume:Math.min(1,Math.max(0,Number(e.volume)))}:{},...e.muted===!0?{muted:!0}:{},...rl(e.fade)?{fade:rl(e.fade)}:{},...il(e.automation)?{automation:il(e.automation)}:{},...fl(e.ducking)?{ducking:fl(e.ducking)}:{},...sl(e.transform)?{transform:sl(e.transform)}:{},...cl(e.crop)?{crop:cl(e.crop)}:{},...e.freeze===!0?{freeze:!0}:{},...Number.isFinite(Number(e.opacity))?{opacity:Math.min(1,Math.max(0,Number(e.opacity)))}:{},...no(e.effect)?{effect:no(e.effect)}:{},...go(e.audioEffect)?{audioEffect:go(e.audioEffect)}:{},...ul(e.transition)?{transition:ul(e.transition)}:{},...dl(e.audioTransition)?{audioTransition:dl(e.audioTransition)}:{},...n?{keyframes:n}:{}}}).filter(e=>e.src):[],i=n===`caption`?`caption`:n===`graphics`?`media`:`text`,a=Cs(n)&&Array.isArray(t.items)?t.items.map((e,t)=>ra(e,t,i)).filter(e=>!!e).sort((e,t)=>e.start-t.start):[],o=!Cs(n)&&Number.isFinite(Number(t.volume))?Math.min(1,Math.max(0,Number(t.volume))):void 0,s=Cs(n)?void 0:rl(t.fade);c.push({id:typeof t.id==`string`?t.id:`${n}-${e+1}`,kind:n,clips:r,items:a,...typeof t.language==`string`&&t.language.trim()?{language:t.language.trim()}:{},...t.style&&typeof t.style==`object`?{style:t.style}:{},...t.muted===!0?{muted:!0}:{},...t.solo===!0?{solo:!0}:{},...o===void 0?{}:{volume:o},...s?{fade:s}:{},...t.locked===!0?{locked:!0}:{},...t.hidden===!0?{hidden:!0}:{}})}c.length===0&&c.push({id:`video-1`,kind:`video`,clips:[],items:[]});let l=new Set,u=Array.isArray(r.markers)?r.markers.map((e,t)=>{let n=Number(e.time);if(!Number.isFinite(n)||n<0)return null;let r=typeof e.name==`string`&&e.name.trim()?e.name.trim():void 0,i=typeof e.id==`string`&&e.id?e.id:`marker-${t+1}`;for(;l.has(i);)i=`${i}-${t+1}`;return l.add(i),{id:i,time:n,...r?{name:r}:{}}}).filter(e=>!!e).sort((e,t)=>e.time-t.time):[],d=new Set(c.flatMap(e=>e.clips.map(e=>e.id))),f=new Map(c.flatMap(e=>e.clips.map(e=>[e.id,e.duration]))),p=Array.isArray(r.masks)?r.masks.map((e,t)=>Ec(e,t,f.get(typeof e.clipId==`string`?e.clipId:``)??1/0)).filter(e=>!!e&&d.has(e.clipId)):[],m=typeof r.cover==`string`&&r.cover.trim()?r.cover.trim():void 0;return{schemaVersion:3,revision:Math.max(0,Number(r.revision)||0),name:i,settings:s,tracks:c,...u.length?{markers:u}:{},...p.length?{masks:p}:{},...m?{cover:m}:{}}},vl=e=>e.muted?0:Math.min(1,Math.max(0,e.volume??1)),yl=(e,t)=>{let n=vl(e);if(n===0)return 0;let r=Math.max(0,e.fade?.fadeIn??0),i=Math.max(0,e.fade?.fadeOut??0),a=r>0?Math.min(1,Math.max(0,t/r)):1,o=i>0?Math.min(1,Math.max(0,(e.duration-t)/i)):1;return n*Math.min(a,o)*Ss(e.automation,t)},X=1e-4,bl=e=>Math.min(1,Math.max(0,e.volume??1));function xl(e){if(e.clips.length===0)return null;let t=1/0,n=-1/0;for(let r of e.clips)t=Math.min(t,r.start),n=Math.max(n,r.start+r.duration);return n>t?{start:t,end:n}:null}function Sl(e,t,n){let r=bl(e);if(r===0)return 0;let i=Math.max(0,e.fade?.fadeIn??0),a=Math.max(0,e.fade?.fadeOut??0);if(i===0&&a===0)return r;let o=t?.start??0,s=t?.end??o,c=Math.max(0,s-o),l=Math.min(c,Math.max(0,n-o)),u=i>0?Math.min(1,l/i):1,d=a>0?Math.min(1,(c-l)/a):1;return r*Math.min(u,d)}function Cl(e,t){let n=(e,t)=>{let n=e.audioTransition?.duration??0;return n>0?Math.min(n/2,e.duration,t.duration):0},r=0;if(t.audioTransition?.kind===`crossfade`){let i=e.clips.filter(e=>e.id!==t.id&&Math.abs(e.start+e.duration-t.start)<=X).sort((e,t)=>e.start-t.start).at(-1);i&&(r=n(t,i))}let i=0,a=e.clips.filter(e=>e.id!==t.id&&e.audioTransition?.kind===`crossfade`&&Math.abs(e.start-(t.start+t.duration))<=X).sort((e,t)=>e.start-t.start)[0];return a&&(i=n(a,t)),{fadeIn:r,fadeOut:i}}function wl(e,t,n){let{fadeIn:r,fadeOut:i}=Cl(e,t),a=1;return r>0&&n<r&&(a*=Math.max(0,n)/r),i>0&&n>t.duration-i&&(a*=Math.max(0,(t.duration-n)/i)),Math.min(1,Math.max(0,a))}function Tl(e,t,n){let r=Math.max(0,e.masterFade?.fadeIn??0),i=Math.max(0,e.masterFade?.fadeOut??0);if(r===0&&i===0)return 1;let a=r>0?Math.min(1,Math.max(0,t/r)):1,o=i>0?Math.min(1,Math.max(0,(n-t)/i)):1;return Math.min(a,o)}function El(e,t,n,r){let i=r-n.start;return yl(n,i)*wl(t,n,i)*Sl(t,xl(t),r)*Tl(e.settings,r,yc(e))}function eu(e,t){let n=e.keyframes;if(!n||n.length===0)return{transform:e.transform??nc,...e.opacity===void 0?{}:{opacity:e.opacity}};let r=Math.min(Math.max(0,t),Math.max(0,e.duration)),i=n[0],a=n[n.length-1];if(r<=i.time)return{transform:i.transform,...i.opacity===void 0?{}:{opacity:i.opacity}};if(r>=a.time)return{transform:a.transform,...a.opacity===void 0?{}:{opacity:a.opacity}};let o=i,s=a;for(let e=1;e<n.length;e+=1)if(n[e].time>=r){o=n[e-1],s=n[e];break}let c=s.time-o.time,l=tc(s.easing,c>0?(r-o.time)/c:0),u=(e,t)=>e+(t-e)*l,d={x:u(o.transform.x,s.transform.x),y:u(o.transform.y,s.transform.y),scale:u(o.transform.scale,s.transform.scale),rotation:u(o.transform.rotation,s.transform.rotation),radius:u(o.transform.radius,s.transform.radius),...(l<.5?o.transform.flipX:s.transform.flipX)===!0?{flipX:!0}:{}},f=o.opacity===void 0&&s.opacity===void 0?void 0:u(o.opacity??1,s.opacity??1);return{transform:d,...f===void 0?{}:{opacity:f}}}var tu=e=>e&&typeof e==`object`&&!Array.isArray(e)?e:void 0,Z=e=>{let t=Number(e);return Number.isFinite(t)?t:void 0},nu=e=>{if(typeof e!=`string`)return;let t=e.trim();return t===``?void 0:t};function ru(e){let t=tu(e);if(!t)return;let n={};for(let e of[`x`,`y`,`scale`,`rotation`,`radius`]){let r=Z(t[e]);r!==void 0&&(n[e]=r)}return t.flipX===!0&&(n.flipX=!0),Object.keys(n).length>0?n:void 0}function iu(e){let t=tu(e);if(!t)return;let n={};for(let e of[`x`,`y`,`w`,`h`]){let r=Z(t[e]);r!==void 0&&(n[e]=r)}return Object.keys(n).length>0?n:void 0}function au(e,t){let n={id:nu(e.id)??`clip-${t+1}`,src:e.src,start:Z(e.at)??0,in:Z(e.in)??0,duration:Z(e.for)??0};e.takes?.length&&(n.takes=e.takes),e.markers?.length&&(n.markers=e.markers.map((e,n)=>({id:nu(e.id)??`cm-${t+1}-${n+1}`,time:Z(e.time)??0,...e.duration&&e.duration>0?{duration:e.duration}:{},...e.name?{name:e.name}:{},...e.comment?{comment:e.comment}:{},...e.color?{color:e.color}:{}}))),e.blendMode&&(n.blendMode=e.blendMode);let r=tu(e.generation);if(r){let e={};nu(r.model)&&(e.model=nu(r.model)),nu(r.prompt)&&(e.prompt=nu(r.prompt));let t=tu(r.params);t&&(e.params=t),Array.isArray(r.references)&&(e.references=r.references),Object.keys(e).length>0&&(n.generation=e)}e.speed!==void 0&&e.speed!==null&&(n.speed=e.speed),e.freeze===!0&&(n.freeze=!0),e.volume!==void 0&&(n.volume=e.volume),e.muted===!0&&(n.muted=!0),e.fade&&(n.fade={fadeIn:Z(e.fade.fadeIn)??0,fadeOut:Z(e.fade.fadeOut)??0}),e.automation?.length&&(n.automation=e.automation.map(e=>({time:Z(e.time)??0,value:Z(e.value)??1}))),e.ducking&&(n.ducking={sourceTrackId:e.ducking.sourceTrackId,threshold:e.ducking.threshold,reduction:e.ducking.reduction,attack:e.ducking.attack,release:e.ducking.release,holdTime:e.ducking.holdTime});let i=ru(e.transform);i&&(n.transform=i);let a=iu(e.crop);a&&(n.crop=a),e.opacity!==void 0&&(n.opacity=e.opacity);let o=tu(e.effect);o&&(n.effect=o);let s=tu(e.audioEffect);s&&(n.audioEffect=s);let c=tu(e.transition);c&&nu(c.kind)&&(n.transition={kind:c.kind,duration:Z(c.duration)??.3});let l=tu(e.audioTransition);return l&&nu(l.kind)&&(n.audioTransition={kind:l.kind,duration:Z(l.duration)??.5}),e.keyframes?.length&&(n.keyframes=e.keyframes.map(e=>{let t=tu(e.transform)??e;return{time:Z(e.time)??0,transform:ru(t)??{},...e.opacity===void 0?{}:{opacity:Z(e.opacity)},...nu(e.easing)?{easing:e.easing}:{}}})),n}function ou(e,t){let n={id:nu(e.id)??`ov-${t+1}`,kind:e.kind,start:Z(e.at)??0,duration:Z(e.for)??0};e.text!==void 0&&(n.text=e.text),e.src&&(n.src=e.src),e.componentId&&(n.componentId=e.componentId),e.componentVersion&&e.componentVersion>0&&(n.componentVersion=e.componentVersion);let r=tu(e.params);r&&Object.keys(r).length>0&&(n.params=r),e.seed!==void 0&&e.seed!==null&&(n.seed=e.seed),e.in!==void 0&&e.in>0&&(n.in=e.in),e.box&&(n.box={x:e.box.x,y:e.box.y,w:e.box.w,h:e.box.h}),e.preset&&(n.preset=e.preset);let i=tu(e.style);i&&Object.keys(i).length>0&&(n.style=i),e.opacity!==void 0&&(n.opacity=e.opacity),e.blendMode&&(n.blendMode=e.blendMode),e.volume!==void 0&&(n.volume=e.volume),e.muted!==void 0&&(n.muted=e.muted);let a=tu(e.animation);a&&nu(a.preset)&&(n.animation={preset:a.preset,...a.inDuration===void 0?{}:{inDuration:Z(a.inDuration)},...a.outDuration===void 0?{}:{outDuration:Z(a.outDuration)},...a.delay===void 0?{}:{delay:Z(a.delay)},...a.easing===void 0?{}:{easing:nu(a.easing)},...a.distance===void 0?{}:{distance:Z(a.distance)},...a.loop===void 0?{}:{loop:nu(a.loop)},...a.loopPeriod===void 0?{}:{loopPeriod:Z(a.loopPeriod)}}),Array.isArray(e.keyframes)&&e.keyframes.length>0&&(n.keyframes=e.keyframes);let o=tu(e.frame);o&&Z(o.width)&&Z(o.width)>0&&(n.frame={width:Z(o.width),color:nu(o.color)??`#ffffff`,...o.radius===void 0?{}:{radius:Z(o.radius)}}),e.shape&&(n.shape=e.shape),e.fill&&(n.fill=e.fill);let s=tu(e.gradient);s&&(n.gradient=s);let c=tu(e.stroke);return c&&(n.stroke=c),e.radius!==void 0&&(n.radius=e.radius),e.rotate!==void 0&&(n.rotate=e.rotate),n}function su(e,t){let n=function(e){switch(e){case`audio`:case`caption`:case`text`:case`graphics`:return e;default:return`video`}}(e.kind),r={id:nu(e.id)??`${n}-${t+1}`,kind:n,clips:(e.clips??[]).map(au),items:(e.overlays??[]).map(ou)};e.language&&(r.language=e.language);let i=tu(e.style);return i&&Object.keys(i).length>0&&(r.style=i),e.muted===!0&&(r.muted=!0),e.solo===!0&&(r.solo=!0),e.volume!==void 0&&(r.volume=e.volume),e.fade&&(r.fade={fadeIn:Z(e.fade.fadeIn)??0,fadeOut:Z(e.fade.fadeOut)??0}),e.locked===!0&&(r.locked=!0),e.hidden===!0&&(r.hidden=!0),r}function cu(e){return{id:e.id,clipId:e.clipId,shape:e.shape,x:e.x,y:e.y,width:e.w,height:e.h,...e.points?.length?{points:e.points}:{},feather:e.feather??0,expansion:e.expansion??0,combine:e.combine??(e.inverted===!0?`subtract`:`add`),inverted:e.inverted===!0,opacity:e.opacity??1,...e.keyframes?.length?{keyframes:e.keyframes}:{}}}function lu(e,t=`timeline`){return _l({schemaVersion:3,revision:Z(e.revision)??0,name:nu(e.name)??t,settings:{width:Z(e.width)||1920,height:Z(e.height)||1080,frameRate:Z(e.fps)||30,...e.masterFade?{masterFade:{fadeIn:Z(e.masterFade.fadeIn)??0,fadeOut:Z(e.masterFade.fadeOut)??0}}:{}},tracks:(e.tracks??[]).map(su),...e.markers?.length?{markers:e.markers.map(e=>({id:e.id,time:Z(e.at)??0,...e.name?{name:e.name}:{}}))}:{},...e.masks?.length?{masks:e.masks.map(cu)}:{},...e.cover?{cover:e.cover}:{}},t)}var uu=/\.(png|jpe?g|webp|gif|avif|bmp|tiff?|svg)$/i,du=e=>uu.test(e);function fu(e){return e.tracks.flatMap((t,n)=>t.clips.map(r=>{let i=tl(e,r.id);return{path:r.src,in:r.in,duration:r.duration,start:r.start,kind:t.kind===`audio`?`audio`:du(r.src)?`image`:`video`,track:n,transform:r.transform,opacity:r.opacity,blendMode:r.blendMode,keyframes:r.keyframes,crop:r.crop,freeze:r.freeze,effect:r.effect,transition:r.transition,speed:r.speed,hidden:t.hidden,...i.length?{masks:i}:{}}}))}function pu(e){return e.tracks.filter(e=>Cs(e.kind)&&!e.hidden).flatMap(e=>e.items.map(t=>e.style?{...t,style:{...e.style,...t.style}}:t))}function mu(e){return e<32||e>=127&&e<=159||e===173||e===847||e===1564||e>=4447&&e<=4448||e>=6068&&e<=6069||e>=6155&&e<=6158||e>=8203&&e<=8207||e>=8234&&e<=8238||e>=8288&&e<=8303||e===12644||e>=65024&&e<=65039||e===65279||e===65440||e>=65520&&e<=65528||e>=113824&&e<=113827||e>=119155&&e<=119162||e>=917504&&e<=921599}var hu=(e,t)=>{if(t<0||t+2>e.length)throw Error(`font table is truncated`);return e[t]<<8|e[t+1]},gu=(e,t)=>{if(t<0||t+4>e.length)throw Error(`font table is truncated`);return(e[t]<<24|e[t+1]<<16|e[t+2]<<8|e[t+3])>>>0},_u=(e,t)=>{if(t<0||t+4>e.length)throw Error(`font table is truncated`);return String.fromCharCode(e[t],e[t+1],e[t+2],e[t+3])},vu=(e,t,n)=>{n<t||t>1114111||e.push([Math.max(0,t),Math.min(1114111,n)])},yu=(e,t,n)=>{let r=hu(e,t+6)>>1,i=t+14,a=i+r*2+2,o=a+r*2,s=o+r*2;s+r*2;for(let t=0;t<r;t+=1){let r=hu(e,a+t*2),c=hu(e,i+t*2);if(r===65535&&c===65535||c<r)continue;let l=hu(e,o+t*2),u=hu(e,s+t*2),d=-1;for(let i=r;i<=c&&i<=65534;i+=1){let a;if(u===0)a=i+l&65535;else{let n=s+t*2+u+(i-r)*2;(a=n+2<=e.length?hu(e,n):0)!==0&&(a=a+l&65535)}a===0?d>=0&&(vu(n,d,i-1),d=-1):d<0&&(d=i)}d>=0&&vu(n,d,Math.min(c,65534))}},bu=(e,t,n)=>{let r=gu(e,t+12);for(let i=0;i<r;i+=1){let r=t+16+i*12,a=gu(e,r),o=gu(e,r+4),s=gu(e,r+8);o<a||vu(n,s===0?a+1:a,o)}},xu=(e,t,n)=>{let r=hu(e,t+6),i=hu(e,t+8);for(let a=0;a<i;a+=1)hu(e,t+10+a*2)!==0&&vu(n,r+a,r+a)},Su=(e,t,n)=>{for(let r=0;r<256;r+=1)e[t+6+r]!==0&&vu(n,r,r)},Cu=e=>{e.sort((e,t)=>e[0]-t[0]||e[1]-t[1]);let t=[];for(let n of e){let e=t[t.length-1];e&&n[0]<=e[1]+1?n[1]>e[1]&&(e[1]=n[1]):t.push([n[0],n[1]])}return t};function wu(e){if(e.length<12)throw Error(`the file is too small to be a font`);let t=_u(e,0);if(t===`wOFF`||t===`wOF2`)throw Error(`WOFF/WOFF2 fonts cannot be checked; use a .ttf or .otf file`);let n=0;if(t===`ttcf`){if(gu(e,8)<1)throw Error(`the TrueType collection has no fonts`);n=gu(e,12)}else{let t=gu(e,0),n=_u(e,0);if(t!==65536&&n!==`OTTO`&&n!==`true`&&n!==`typ1`)throw Error(`the file is not a TrueType/OpenType font`)}let r=hu(e,n+4),i=-1;for(let t=0;t<r;t+=1){let r=n+12+t*16;if(_u(e,r)===`cmap`){i=gu(e,r+8);break}}if(i<0)throw Error(`the font has no cmap table`);let a=hu(e,i+2),o=[],s=0;for(let t=0;t<a;t+=1){let n=i+4+t*8,r=hu(e,n),a=hu(e,n+2),c=i+gu(e,n+4);if(r!==0&&(r!==3||a!==1&&a!==10))continue;let l=hu(e,c);l===4?(yu(e,c,o),s+=1):l===12?(bu(e,c,o),s+=1):l===6?(xu(e,c,o),s+=1):l===0&&(Su(e,c,o),s+=1)}if(s===0)throw Error(`the font has no supported Unicode cmap subtable`);let c=Cu(o);return{ranges:c,covers(e){let t=0,n=c.length-1;for(;t<=n;){let r=t+n>>1,[i,a]=c[r];if(e<i)n=r-1;else if(e>a)t=r+1;else return!0}return!1}}}var Tu=e=>{let t=e.codePointAt(0);return t===void 0||mu(t)?!1:!/\s/u.test(e)};function Eu(e,t){let n=[];for(let r of Array.from(t)){if(!Tu(r)||n.includes(r))continue;let t=r.codePointAt(0);e.covers(t)||n.push(r)}return n}function ed(e){return e.slice(0,12).map(e=>`${e} (U+${(e.codePointAt(0)??0).toString(16).toUpperCase().padStart(4,`0`)})`).join(`, `)}var td=[`.ttf`,`.otf`],nd=new Map,rd=new Map,id=(e,t)=>`${e.replace(/[\\/]+$/,``)}/${t}`;function ad(e){let t=dr(e);return t?[...new Set([t.family,...t.aliases,t.label])]:[]}function od(e){if(typeof document>`u`)return;let t=document.createElement(`canvas`).getContext(`2d`);if(!t)return;let n=`mmmmmmmmmmlliWw汉字测试0123456789`,r=[`monospace`,`serif`,`sans-serif`],i=r.map(e=>(t.font=`72px ${e}`,t.measureText(n).width));for(let a of ad(e))if(r.some((e,r)=>(t.font=`72px ${vr(a)}, ${e}`,Math.abs(t.measureText(n).width-i[r])>.01)))return a}async function sd(e,t){let n=nd.get(e);if(n)return n;let r=rd.get(e);if(r)return r;let i=(async()=>{let n=t.fontDirectory?.trim()??``,r=null,i=``,a;if(n)for(let a of td){let o=id(n,`${e}${a}`);try{let e=await t.readFile(o);if(e.byteLength>0){r=e,i=o;break}}catch{}}if(!r){let t=od(e);if(!t){let t=dr(e),r=n?`put ${e}.ttf (or ${e}.otf) in ${n}`:`no font directory was given (expected <workspace>/timelines/fonts)`;throw Error(`Project font "${e}" is missing: ${r}`+(t?`, or install "${t.family}" (${t.label}) on this machine. `:`. `)+`Text is not rendered with a fallback font.`)}let r={path:t,systemFamily:t};return nd.set(e,r),r}try{a=wu(r)}catch(t){throw Error(`Project font "${e}" at ${i} could not be read: ${t instanceof Error?t.message:String(t)}`)}try{if(typeof document<`u`&&typeof FontFace==`function`){let t=r.buffer.slice(r.byteOffset,r.byteOffset+r.byteLength),n=new FontFace(_r(e),t);await n.load(),document.fonts.add(n)}}catch(t){throw Error(`Project font "${e}" at ${i} could not be loaded in this browser: ${t instanceof Error?t.message:String(t)}`)}let o=new Uint8Array(r.byteLength);o.set(r);let s={coverage:a,path:i,bytes:o};return nd.set(e,s),s})();rd.set(e,i);try{return await i}finally{rd.delete(e)}}function cd(e){let t=new Map;for(let n of e){if(!si(n))continue;let e=n.style?.fontFamily,r=cr;if(e&&e.trim()){let t=pr(e);if(!t)throw Error(mr(e));r=t}let i=n.text??``;if(!i.trim())continue;let a=t.get(r)??[];a.push(i),t.set(r,a)}return t}async function ld(e,t){let n=cd(e);for(let[e,r]of n){let n=await sd(e,t);if(!n.coverage)continue;let i=[];for(let e of r)for(let t of Eu(n.coverage,e))i.includes(t)||i.push(t);if(i.length>0)throw Error(`Project font "${e}" has no glyph for ${ed(i)}. Change the text or the font — the render is refused rather than falling back to a system font.`)}}async function ud(e,t){let n=gr(e),r=await sd(n,t);return{id:n,path:r.path,...r.bytes?{bytes:r.bytes}:{},...r.coverage?{coverage:r.coverage}:{},...r.systemFamily?{systemFamily:r.systemFamily}:{}}}function dd(e){let t=gr(e),n=nd.get(t);if(!n)throw Error(`Project font "${t}" is not loaded; call ensureTimelineFonts before drawing — system font fallback is disabled.`);return vr(n.systemFamily??_r(t))}var fd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:.08,y:.2,w:.84,h:.5},contentParams:[{key:`headline`,label:`主文案`,type:`string`,default:`蓝蝶`},{key:`subline`,label:`副文案`,type:`string`,default:`轻一点，快一点`},{key:`accent`,label:`主色`,type:`color`,default:`#3b82f6`}],params:[{key:`rise`,label:`上移幅度`,type:`number`,min:0,max:120,step:4,default:36}]},pd={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:.25,y:.22,w:.5,h:.5},contentParams:[{key:`title`,label:`卡片标题`,type:`string`,default:`Glass`},{key:`accent`,label:`强调色`,type:`color`,default:`#38bdf8`}],params:[{key:`spin`,label:`旋转速度`,type:`number`,min:0,max:2,step:.1,default:.8}]},md={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`name`,label:`姓名`,type:`string`,default:`张明`},{key:`role`,label:`职位 / 说明`,type:`string`,default:`产品设计师`},{key:`accent`,label:`主色`,type:`color`,default:`#3b82f6`}],params:[{key:`width`,label:`底板宽度占比`,type:`number`,min:.25,max:.9,step:.05,default:.46},{key:`position`,label:`位置`,type:`enum`,options:[`left`,`center`,`right`],default:`left`}]},hd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`label`,label:`说明`,type:`string`,default:`累计播放`},{key:`value`,label:`目标数值`,type:`number`,default:26888},{key:`prefix`,label:`前缀`,type:`string`,default:``},{key:`suffix`,label:`后缀`,type:`string`,default:`元`},{key:`accent`,label:`主色`,type:`color`,default:`#f59e0b`}],params:[{key:`duration`,label:`滚动时长（秒）`,type:`number`,min:.2,max:5,step:.1,default:1.4},{key:`decimals`,label:`小数位`,type:`number`,min:0,max:2,step:1,default:0}]},gd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`label`,label:`指标名称`,type:`string`,default:`目标完成度`},{key:`value`,label:`百分比`,type:`number`,default:72},{key:`accent`,label:`主色`,type:`color`,default:`#22c55e`}],params:[{key:`duration`,label:`增长时长（秒）`,type:`number`,min:.2,max:5,step:.1,default:1.2},{key:`showPercent`,label:`显示百分比`,type:`boolean`,default:!0}]},_d={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`headline`,label:`促销语`,type:`string`,default:`限时特惠`},{key:`price`,label:`价格 / 主文案`,type:`string`,default:`¥99`},{key:`accent`,label:`主色`,type:`color`,default:`#ef4444`}],params:[{key:`pulse`,label:`呼吸光环`,type:`boolean`,default:!0},{key:`wobble`,label:`摆动角度`,type:`number`,min:0,max:10,step:1,default:3}]},vd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:10,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`label`,label:`标题`,type:`string`,default:`限时倒计时`},{key:`seconds`,label:`倒计时秒数`,type:`number`,default:10},{key:`unit`,label:`单位`,type:`string`,default:`秒`},{key:`accent`,label:`主色`,type:`color`,default:`#ef4444`}],params:[]},yd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`主文案`,type:`string`,default:`恭喜`},{key:`accent`,label:`主色`,type:`color`,default:`#f59e0b`}],params:[{key:`count`,label:`彩纸数量`,type:`number`,min:20,max:120,step:10,default:60}]},bd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`text`,label:`字幕文本`,type:`multiline`,default:`轻一点，快一点，让创作更简单`},{key:`accent`,label:`高亮色`,type:`color`,default:`#fde047`},{key:`highlightColor`,label:`高亮上的文字色`,type:`color`,default:`#111827`}],params:[{key:`duration`,label:`总时长（秒）`,type:`number`,min:.5,max:60,step:.1,default:4},{key:`mode`,label:`高亮方式`,type:`enum`,options:[`box`,`color`,`pop`],default:`box`},{key:`maxWidth`,label:`行宽占比`,type:`number`,min:.3,max:.95,step:.05,default:.82}]},xd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`季度销量`},{key:`data`,label:`数据（每行 标签|数值）`,type:`multiline`,default:`一季度|128
二季度|186
三季度|242
四季度|310`},{key:`unit`,label:`单位`,type:`string`,default:``},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`duration`,label:`增长时长（秒）`,type:`number`,min:.3,max:10,step:.1,default:1.6},{key:`showValues`,label:`显示数值`,type:`boolean`,default:!0}]},Sd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`TOP 榜单`},{key:`items`,label:`条目（每行 名称|数值 或 图片|名称|数值）`,type:`multiline`,default:`星际漫游|9.6
长夜将明|9.2
海岸线|8.9
风起时|8.5`},{key:`unit`,label:`数值后缀`,type:`string`,default:`分`},{key:`accent`,label:`主色`,type:`color`,default:`#f59e0b`}],params:[{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:8,step:.1,default:1.4},{key:`showBars`,label:`显示数值条`,type:`boolean`,default:!0}]},Cd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`增长趋势`},{key:`data`,label:`数据（每行 标签|数值）`,type:`multiline`,default:`1月|120
2月|168
3月|210
4月|255
5月|310
6月|362`},{key:`unit`,label:`单位`,type:`string`,default:``},{key:`accent`,label:`主色`,type:`color`,default:`#22c55e`}],params:[{key:`duration`,label:`绘制时长（秒）`,type:`number`,min:.3,max:10,step:.1,default:1.8},{key:`area`,label:`填充区域`,type:`boolean`,default:!0}]},wd={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`prompt`,label:`用户消息`,type:`multiline`,default:`帮我把这段口播剪成 30 秒短视频`},{key:`answer`,label:`AI 回复`,type:`multiline`,default:`好的，已按节奏剪成 3 个镜头，并加上字幕与配乐。`},{key:`userName`,label:`用户名称`,type:`string`,default:`我`},{key:`aiName`,label:`AI 名称`,type:`string`,default:`Vivat`},{key:`accent`,label:`主色`,type:`color`,default:`#6366f1`}],params:[{key:`duration`,label:`总时长（秒）`,type:`number`,min:1,max:30,step:.5,default:4.5},{key:`typing`,label:`打字机效果`,type:`boolean`,default:!0}]},Td={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`headline`,label:`主标题`,type:`string`,default:`让创意自由生长`},{key:`highlight`,label:`强调词（主标题中的片段）`,type:`string`,default:`自由`},{key:`subline`,label:`副标题`,type:`string`,default:``},{key:`accent`,label:`强调色`,type:`color`,default:`#f59e0b`}],params:[{key:`mode`,label:`入场方式`,type:`enum`,options:[`mask`,`slide`,`stagger`],default:`mask`},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:5,step:.1,default:1.2}]},Ed={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`今日要点`},{key:`items`,label:`要点（每行一条）`,type:`multiline`,default:`明确目标，先完成最小闭环
把复杂问题拆成可验证的小步骤
每天复盘一次，记录偏差与改进`},{key:`accent`,label:`主色`,type:`color`,default:`#22c55e`}],params:[{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:8,step:.1,default:1.4},{key:`marker`,label:`标记样式`,type:`enum`,options:[`check`,`number`,`dot`],default:`check`}]},ef={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`quote`,label:`金句内容`,type:`multiline`,default:`真正限制你的，
从来不是工具，
而是想象力。`},{key:`author`,label:`署名`,type:`string`,default:`— 每日一句`},{key:`accent`,label:`主色`,type:`color`,default:`#a78bfa`}],params:[{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:8,step:.1,default:1.5},{key:`align`,label:`对齐`,type:`enum`,options:[`left`,`center`],default:`left`}]},tf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`label`,label:`标注文字`,type:`string`,default:`看这里`},{key:`accent`,label:`主色`,type:`color`,default:`#f59e0b`}],params:[{key:`targetX`,label:`目标 X（0-1）`,type:`number`,min:0,max:1,step:.01,default:.5},{key:`targetY`,label:`目标 Y（0-1）`,type:`number`,min:0,max:1,step:.01,default:.4},{key:`size`,label:`圈的大小`,type:`number`,min:.5,max:2,step:.1,default:1}]},nf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题（可空）`,type:`string`,default:`正在播放`},{key:`accent`,label:`主色`,type:`color`,default:`#a78bfa`}],params:[{key:`bars`,label:`柱数量`,type:`number`,min:16,max:64,step:4,default:36},{key:`style`,label:`样式`,type:`enum`,options:[`bars`,`mirror`,`circle`],default:`bars`}]},rf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`渠道占比`},{key:`data`,label:`数据（每行 标签|数值）`,type:`multiline`,default:`自然流量|45
搜索|30
社交媒体|25`},{key:`unit`,label:`单位`,type:`string`,default:`%`},{key:`centerLabel`,label:`中心说明`,type:`string`,default:`总计`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`duration`,label:`绘制时长（秒）`,type:`number`,min:.3,max:8,step:.1,default:1.4},{key:`thickness`,label:`环厚度`,type:`number`,min:.15,max:.45,step:.05,default:.28}]},af={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`date`,label:`日期`,type:`string`,default:`2026.12.23`},{key:`time`,label:`时间`,type:`string`,default:`18:30`},{key:`location`,label:`地点`,type:`string`,default:`上海 · 外滩`},{key:`accent`,label:`主色`,type:`color`,default:`#f43f5e`}],params:[{key:`rec`,label:`录制红点`,type:`boolean`,default:!0},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.2,max:3,step:.1,default:.8}]},of={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`headline`,label:`主标题`,type:`string`,default:`OPEN MIC`},{key:`subline`,label:`副标题`,type:`string`,default:`今晚 20:00`},{key:`accent`,label:`霓虹色`,type:`color`,default:`#22d3ee`}],params:[{key:`flicker`,label:`闪烁`,type:`boolean`,default:!0},{key:`glitch`,label:`故障错位`,type:`boolean`,default:!0}]},sf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`综合评分`},{key:`score`,label:`分数`,type:`number`,default:4.6},{key:`accent`,label:`主色`,type:`color`,default:`#fbbf24`}],params:[{key:`max`,label:`满分`,type:`number`,min:1,max:10,step:1,default:5},{key:`duration`,label:`动画时长（秒）`,type:`number`,min:.3,max:6,step:.1,default:1.2}]},cf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`image`,label:`主图`,type:`asset`,default:``},{key:`video`,label:`主视频（优先于主图）`,type:`asset`,default:``},{key:`background`,label:`背景层（可选）`,type:`asset`,default:``},{key:`foreground`,label:`前景层（可选，透明 PNG）`,type:`asset`,default:``},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`move`,label:`运镜`,type:`enum`,options:[`push-in`,`pull-out`,`pan-left`,`pan-right`,`drift`],default:`push-in`},{key:`strength`,label:`幅度`,type:`number`,min:.4,max:2,step:.1,default:1},{key:`duration`,label:`运镜时长（秒）`,type:`number`,min:.5,max:20,step:.1,default:4},{key:`dim`,label:`压暗程度`,type:`number`,min:0,max:.8,step:.05,default:.12}]},lf={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`logo`,label:`Logo 图片（PNG，可空）`,type:`asset`,default:``},{key:`name`,label:`品牌名（无 Logo 时使用）`,type:`string`,default:`VIVAT`},{key:`tagline`,label:`副标题`,type:`string`,default:`AI VIDEO AGENT`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`duration`,label:`揭示时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1.2},{key:`spin`,label:`摆动速度`,type:`number`,min:0,max:2,step:.1,default:.35}]},uf={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`image`,label:`照片`,type:`asset`,default:``},{key:`caption`,label:`图片说明`,type:`string`,default:`MEMORY · 2026`},{key:`accent`,label:`主色`,type:`color`,default:`#f59e0b`}],params:[{key:`motion`,label:`动效`,type:`enum`,options:[`float`,`swing`,`flip`],default:`float`},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1}]},df={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`image`,label:`产品图（透明 PNG 更佳）`,type:`asset`,default:``},{key:`title`,label:`标题`,type:`string`,default:`新品首发`},{key:`price`,label:`价格 / 标签`,type:`string`,default:`¥199`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`mode`,label:`悬浮方式`,type:`enum`,options:[`float`,`pulse`,`swing`],default:`float`},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1}]},ff={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`cover`,label:`专辑封面`,type:`asset`,default:``},{key:`title`,label:`歌曲 / 节目名`,type:`string`,default:`Night Drive`},{key:`artist`,label:`歌手 / 作者`,type:`string`,default:`VIVAT Radio`},{key:`accent`,label:`主色`,type:`color`,default:`#f472b6`}],params:[{key:`style`,label:`样式`,type:`enum`,options:[`vinyl`,`bars`,`minimal`],default:`vinyl`},{key:`duration`,label:`循环周期（秒）`,type:`number`,min:1,max:30,step:.5,default:5}]},pf={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`image`,label:`屏幕截图 / 画面`,type:`asset`,default:``},{key:`video`,label:`视频画面（优先于截图）`,type:`asset`,default:``},{key:`title`,label:`地址栏文字（浏览器）`,type:`string`,default:`vivat.ai`},{key:`caption`,label:`底部说明`,type:`string`,default:``},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`device`,label:`设备`,type:`enum`,options:[`browser`,`phone`,`tablet`],default:`browser`},{key:`motion`,label:`运镜`,type:`enum`,options:[`float`,`sway`,`flip`],default:`float`},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1}]},mf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`before`,label:`Before 图片`,type:`asset`,default:``},{key:`after`,label:`After 图片`,type:`asset`,default:``},{key:`beforeLabel`,label:`Before 标签`,type:`string`,default:`BEFORE`},{key:`afterLabel`,label:`After 标签`,type:`string`,default:`AFTER`},{key:`accent`,label:`主色`,type:`color`,default:`#ffffff`}],params:[{key:`mode`,label:`模式`,type:`enum`,options:[`wipe`,`slider`],default:`wipe`},{key:`direction`,label:`方向`,type:`enum`,options:[`left-to-right`,`right-to-left`,`top-to-bottom`],default:`left-to-right`},{key:`duration`,label:`对比时长（秒）`,type:`number`,min:.5,max:20,step:.1,default:3},{key:`showLabels`,label:`显示标签`,type:`boolean`,default:!0}]},hf={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`images`,label:`图片列表（每行 图片|说明，最多 6 张）`,type:`multiline`,default:``},{key:`title`,label:`标题（可空）`,type:`string`,default:`MEMORIES`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`motion`,label:`运镜`,type:`enum`,options:[`orbit`,`pan`,`float`],default:`orbit`},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:8,step:.1,default:1.2},{key:`gap`,label:`卡片间距`,type:`number`,min:.9,max:2.4,step:.05,default:1.45}]},gf={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`scene`,label:`场景 JSON（objects/lights/ground/background；actor 可加 action: stand|walk|run|wave|point|talk|sit）`,type:`multiline`,default:JSON.stringify({background:`#05070d`,ground:{color:`#0f172a`,grid:!0},objects:[{name:`Hero`,shape:`actor`,color:`#38bdf8`,at:[-.9,0,0],size:[.6,1.7,.6],anim:[[0,-.9,0,0],[4,.7,0,.5]]},{name:`Box`,shape:`box`,color:`#f59e0b`,at:[1.7,.5,-.9],size:[1,1,1]}],lights:[{color:`#ffffff`,intensity:2,at:[3,5,4]}]},null,2)},{key:`camera`,label:`相机关键帧 JSON（t/pos/look/fov）`,type:`multiline`,default:JSON.stringify([{t:0,pos:[0,2.3,6.8],look:[0,.9,0],fov:40},{t:4,pos:[1.6,1.9,5.2],look:[0,.9,.2],fov:36}],null,2)},{key:`backdrop`,label:`场景图背景（生图直出的宽幅图即可，可选）`,type:`asset`,default:``},{key:`shot`,label:`镜号 / 镜头名（HUD）`,type:`string`,default:`SHOT 01 · TRACKING`},{key:`notes`,label:`镜头说明（HUD）`,type:`string`,default:`35mm · dolly in · previz`}],params:[{key:`grid`,label:`地面网格`,type:`boolean`,default:!0},{key:`hud`,label:`镜头 HUD`,type:`boolean`,default:!0},{key:`transparent`,label:`透明背景（叠加实拍/底图）`,type:`boolean`,default:!1},{key:`backdropMode`,label:`场景图方式`,type:`enum`,options:[`cylinder`,`screen`],default:`cylinder`},{key:`backdropRotation`,label:`场景图旋转（度）`,type:`number`,min:-180,max:180,step:5,default:0},{key:`backdropDim`,label:`场景图压暗`,type:`number`,min:0,max:.8,step:.05,default:.2},{key:`duration`,label:`镜头时长（秒，HUD 进度）`,type:`number`,min:.5,max:120,step:.5,default:4}]},_f={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`avatar`,label:`头像 / Logo（可选）`,type:`asset`,default:``},{key:`name`,label:`账号名称`,type:`string`,default:`蓝蝶工作室`},{key:`handle`,label:`账号 ID`,type:`string`,default:`@vivat_studio`},{key:`headline`,label:`主文案`,type:`string`,default:`关注我，下期更精彩`},{key:`cta`,label:`按钮文案`,type:`string`,default:`关注`},{key:`counts`,label:`互动数据（每行 标签|数值）`,type:`multiline`,default:`点赞|12.8w
评论|3860
分享|2.4w`},{key:`accent`,label:`主色`,type:`color`,default:`#fe2c55`}],params:[{key:`showBackdrop`,label:`显示暗色底板`,type:`boolean`,default:!0},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1.2}]},vf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`avatar`,label:`头像（可选）`,type:`asset`,default:``},{key:`name`,label:`昵称`,type:`string`,default:`@小蓝同学`},{key:`text`,label:`评论内容`,type:`multiline`,default:`这期真的讲透了，已收藏！`},{key:`meta`,label:`时间 / 来源`,type:`string`,default:`2小时前 · 回复`},{key:`likes`,label:`点赞数`,type:`string`,default:`1.2w`},{key:`reply`,label:`作者回复（可选）`,type:`multiline`,default:`谢谢支持～下期见`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`style`,label:`主题`,type:`enum`,options:[`dark`,`light`],default:`dark`},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1},{key:`showLikes`,label:`显示点赞`,type:`boolean`,default:!0},{key:`showReply`,label:`显示作者回复`,type:`boolean`,default:!0}]},yf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`background`,label:`背景图（可选）`,type:`asset`,default:``},{key:`chapter`,label:`章节标签`,type:`string`,default:`第 01 章`},{key:`title`,label:`章节标题`,type:`string`,default:`从零开始`},{key:`subtitle`,label:`副标题`,type:`string`,default:`先看清问题，再动手解决`},{key:`points`,label:`回顾 / 要点（每行一条，可选）`,type:`multiline`,default:`上一期：为什么总是三分钟热度
本期看点：把目标拆到每天能完成`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`align`,label:`对齐`,type:`enum`,options:[`left`,`center`],default:`left`},{key:`dim`,label:`背景压暗`,type:`number`,min:0,max:.85,step:.05,default:.5},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1.2}]},bf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`核心参数`},{key:`columns`,label:`表头（列用 | 分隔）`,type:`string`,default:`项目|标准版|Pro`},{key:`rows`,label:`数据（每行 项目|值1|值2...）`,type:`multiline`,default:`屏幕|6.1 英寸|6.7 英寸
芯片|A18|A18 Pro
续航|22 小时|29 小时
起售价|¥5999|¥7999`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`highlightColumn`,label:`高亮列（0 不高亮，列号从 1 起）`,type:`number`,min:0,max:4,step:1,default:3},{key:`zebra`,label:`斑马纹`,type:`boolean`,default:!0},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:6,step:.1,default:1.6}]},xf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`2026 年度成绩单`},{key:`metrics`,label:`指标（每行 标签|数值|单位|变化）`,type:`multiline`,default:`用户增长|120|万|+38%
内容播放|8.6|亿|+52%
创作者|3.2|万|+24%
满意度|98.6|%|+1.2%`},{key:`background`,label:`背景图（可选）`,type:`asset`,default:``},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`columns`,label:`每行列数`,type:`number`,min:1,max:4,step:1,default:2},{key:`duration`,label:`数字滚动时长（秒）`,type:`number`,min:.3,max:6,step:.1,default:2.2},{key:`showTrend`,label:`显示变化`,type:`boolean`,default:!0},{key:`showBackdrop`,label:`显示深色背景`,type:`boolean`,default:!0}]},Sf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题（可选）`,type:`string`,default:`怎么选？`},{key:`leftImage`,label:`左侧图片`,type:`asset`,default:``},{key:`rightImage`,label:`右侧图片`,type:`asset`,default:``},{key:`leftName`,label:`左侧名称`,type:`string`,default:`方案 A`},{key:`rightName`,label:`右侧名称`,type:`string`,default:`方案 B`},{key:`features`,label:`对比项（每行 项目|左值|右值）`,type:`multiline`,default:`价格|¥399|¥299
续航|30 天|14 天
重量|180g|220g
售后|1 年|2 年`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`winner`,label:`胜出方`,type:`enum`,options:[`none`,`left`,`right`],default:`right`},{key:`showVS`,label:`显示 VS 徽章`,type:`boolean`,default:!0},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:5,step:.1,default:1.5}]},Cf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题（可选）`,type:`string`,default:`品牌历程`},{key:`events`,label:`事件（每行 时间|标题|说明）`,type:`multiline`,default:`2021|工作室成立|从三个人开始做第一支片子
2023|首款产品上线|半年积累 10 万用户
2025|出海|进入 12 个国家和地区
2026|AI 视频 Agent|一句话生成完整短片`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`orientation`,label:`排布`,type:`enum`,options:[`auto`,`horizontal`,`vertical`],default:`auto`},{key:`showDesc`,label:`显示说明`,type:`boolean`,default:!0},{key:`showCards`,label:`显示卡片底板`,type:`boolean`,default:!0},{key:`duration`,label:`展开时长（秒）`,type:`number`,min:.3,max:10,step:.1,default:2.4}]},wf={version:1,three:!1,fontFamily:`noto-sans-sc`,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`话题标题（可选）`,type:`string`,default:`圆桌对谈`},{key:`leftVideo`,label:`左侧视频`,type:`asset`,default:``},{key:`rightVideo`,label:`右侧视频`,type:`asset`,default:``},{key:`leftImage`,label:`左侧兜底图`,type:`asset`,default:``},{key:`rightImage`,label:`右侧兜底图`,type:`asset`,default:``},{key:`leftName`,label:`左侧姓名`,type:`string`,default:`林小满`},{key:`leftRole`,label:`左侧身份`,type:`string`,default:`产品负责人`},{key:`rightName`,label:`右侧姓名`,type:`string`,default:`陈一鸣`},{key:`rightRole`,label:`右侧身份`,type:`string`,default:`特邀主持`},{key:`speakers`,label:`发言时间表（left:0-2,right:2-4）`,type:`string`,default:`left:0-2.2,right:2.2-4.6,left:4.6-8`},{key:`accent`,label:`主色`,type:`color`,default:`#38bdf8`}],params:[{key:`layout`,label:`布局`,type:`enum`,options:[`auto`,`horizontal`,`vertical`],default:`auto`},{key:`highlight`,label:`高亮方式`,type:`enum`,options:[`schedule`,`left`,`right`,`none`],default:`schedule`},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:4,step:.1,default:1},{key:`showWave`,label:`显示声波`,type:`boolean`,default:!0},{key:`dimInactive`,label:`非发言方压暗`,type:`number`,min:0,max:.8,step:.05,default:.45}]},Tf={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:6,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`title`,label:`标题`,type:`string`,default:`GALAXY`},{key:`accent`,label:`主色`,type:`color`,default:`#22d3ee`},{key:`accent2`,label:`辅色`,type:`color`,default:`#a855f7`}],params:[{key:`count`,label:`粒子数量`,type:`number`,min:4e3,max:6e4,step:1e3,default:24e3},{key:`arms`,label:`旋臂数量`,type:`number`,min:2,max:8,step:1,default:4},{key:`tilt`,label:`倾角（度）`,type:`number`,min:0,max:90,step:1,default:58},{key:`duration`,label:`自转时长（秒）`,type:`number`,min:.3,max:20,step:.1,default:6}]},Ef={version:1,three:!0,defaultDuration:5,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`accent`,label:`主色`,type:`color`,default:`#22d3ee`},{key:`accent2`,label:`辅色`,type:`color`,default:`#a855f7`}],params:[{key:`shape`,label:`几何体`,type:`enum`,options:[`knot`,`sphere`,`heart`,`helix`],default:`knot`},{key:`count`,label:`粒子数量`,type:`number`,min:4e3,max:6e4,step:1e3,default:2e4},{key:`spin`,label:`旋转速度`,type:`number`,min:0,max:2,step:.1,default:.6},{key:`duration`,label:`入场时长（秒）`,type:`number`,min:.3,max:20,step:.1,default:5}]},ep={version:1,three:!0,defaultDuration:2,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`accent`,label:`主色`,type:`color`,default:`#22d3ee`},{key:`accent2`,label:`辅色`,type:`color`,default:`#a855f7`}],params:[{key:`count`,label:`粒子数量`,type:`number`,min:4e3,max:6e4,step:1e3,default:2e4},{key:`rings`,label:`扩散光环`,type:`boolean`,default:!0},{key:`flare`,label:`中心闪光`,type:`boolean`,default:!0},{key:`duration`,label:`爆炸时长（秒）`,type:`number`,min:.5,max:4,step:.1,default:1.6}]},tp={version:1,three:!0,fontFamily:`noto-sans-sc`,defaultDuration:4,defaultBox:{x:0,y:0,w:1,h:1},contentParams:[{key:`text`,label:`主文字`,type:`string`,default:`VIVAT`},{key:`subline`,label:`副文字`,type:`string`,default:``},{key:`accent`,label:`主色`,type:`color`,default:`#22d3ee`},{key:`accent2`,label:`辅色`,type:`color`,default:`#a855f7`}],params:[{key:`count`,label:`粒子数量`,type:`number`,min:4e3,max:6e4,step:1e3,default:24e3},{key:`fontFamily`,label:`字体`,type:`string`,default:`noto-sans-sc`},{key:`duration`,label:`汇聚时长（秒）`,type:`number`,min:.5,max:10,step:.1,default:4}]},Q=`
(function () {
  function rngOf(seed) {
    var s = (seed >>> 0) || 0x9e3779b9
    return function () {
      s = (s + 0x6d2b79f5) >>> 0
      var t = s
      t = Math.imul(t ^ (t >>> 15), t | 1)
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296
    }
  }
  function clampNum(v, lo, hi, fallback) {
    var n = Number(v)
    return isFinite(n) ? Math.min(hi, Math.max(lo, n)) : fallback
  }
  function hexRgb(hex) {
    var s = String(hex || '#22d3ee').replace('#', '')
    var full = s.length === 3 ? s[0] + s[0] + s[1] + s[1] + s[2] + s[2] : s
    var n = parseInt(full, 16)
    if (!isFinite(n) || full.length !== 6) return [0.13, 0.83, 0.93]
    return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255]
  }
  function mixRgb(a, b, t) {
    return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t]
  }
  var P_VERT = 'attribute vec3 aColor; attribute float aSize; varying vec3 vColor; uniform float uScale; void main(){ vColor = aColor; vec4 mv = modelViewMatrix * vec4(position, 1.0); gl_PointSize = max(1.0, aSize * uScale / max(0.8, -mv.z)); gl_Position = projectionMatrix * mv; }'
  var P_FRAG = 'varying vec3 vColor; uniform float uAlpha; void main(){ vec2 d = gl_PointCoord - vec2(0.5); float r = length(d); if (r > 0.5) discard; float a = smoothstep(0.5, 0.0, r) * uAlpha; gl_FragColor = vec4(vColor, a); }'
  function makeKit(T, host, count) {
    var geo = new T.BufferGeometry()
    var pos = new Float32Array(count * 3)
    var col = new Float32Array(count * 3)
    var siz = new Float32Array(count)
    geo.setAttribute('position', new T.BufferAttribute(pos, 3))
    geo.setAttribute('aColor', new T.BufferAttribute(col, 3))
    geo.setAttribute('aSize', new T.BufferAttribute(siz, 1))
    var mat = new T.ShaderMaterial({
      uniforms: { uScale: { value: Math.max(8, host.height * 0.012) }, uAlpha: { value: 1 } },
      vertexShader: P_VERT,
      fragmentShader: P_FRAG,
      transparent: true,
      depthWrite: false,
      depthTest: false,
      blending: T.AdditiveBlending,
    })
    var points = new T.Points(geo, mat)
    points.frustumCulled = false
    return { geo: geo, mat: mat, points: points, pos: pos, col: col, siz: siz }
  }
  function makeStage(T, host) {
    var renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
    renderer.setPixelRatio(1)
    renderer.setSize(host.width, host.height, false)
    renderer.setClearColor(0x000000, 0)
    var scene = new T.Scene()
    var aspect = host.width / Math.max(1, host.height)
    var camera = new T.PerspectiveCamera(40, aspect, 0.1, 120)
    scene.add(camera)
    return { renderer: renderer, scene: scene, camera: camera, aspect: aspect }
  }
  function labelPlane(T, text, family, color, widthWorld, heightWorld) {
    var cw = 1024, ch = 256
    var cv = new OffscreenCanvas(cw, ch)
    var ctx = cv.getContext('2d')
    ctx.clearRect(0, 0, cw, ch)
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillStyle = color
    ctx.font = '800 150px ' + family
    ctx.fillText(String(text || ''), cw / 2, ch / 2, cw * 0.9)
    var tex = new T.CanvasTexture(cv)
    tex.minFilter = T.LinearFilter
    tex.magFilter = T.LinearFilter
    if ('SRGBColorSpace' in T) tex.colorSpace = T.SRGBColorSpace
    tex.needsUpdate = true
    var geo = new T.PlaneGeometry(widthWorld, heightWorld)
    var mat = new T.MeshBasicMaterial({ map: tex, transparent: true, depthWrite: false, depthTest: false, toneMapped: false })
    var mesh = new T.Mesh(geo, mat)
    mesh.frustumCulled = false
    return { mesh: mesh, geo: geo, mat: mat, tex: tex }
  }
`,np=Q+`
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.params = params
      this.count = Math.round(clampNum(params.count, 4000, 60000, 24000))
      this.arms = Math.round(clampNum(params.arms, 2, 8, 4))
      this.tilt = clampNum(params.tilt, 0, 90, 58) * Math.PI / 180
      this.dur = clampNum(params.duration, 0.3, 20, 6)
      const rng = rngOf((Number(host.seed) || 0) * 2654435761 + 0x51ed)
      const ca = hexRgb(params.accent), cb = hexRgb(params.accent2)
      const stage = makeStage(T, host)
      const kit = makeKit(T, host, this.count)
      const seeds = []
      for (let i = 0; i < this.count; i++) {
        const core = rng() < 0.12
        const r = core ? 0.03 + Math.pow(rng(), 1.6) * 0.22 : 0.18 + Math.pow(rng(), 0.62) * 0.82
        const arm = Math.floor(rng() * this.arms)
        const jitter = (rng() + rng() + rng() - 1.5) * (0.38 - 0.18 * r)
        const ang0 = arm / this.arms * Math.PI * 2 + r * 2.9 + jitter
        const y0 = (rng() + rng() + rng() - 1.5) * 0.16 * (1.1 - r) * (core ? 0.5 : 1)
        const speed = (0.4 + 1.55 / (0.35 + r * 1.2)) * 2.2 / this.dur
        const phase = rng() * Math.PI * 2
        const tw = rng()
        let c = mixRgb(ca, cb, clampNum(rng() * 0.6 + r * 0.4 + (core ? 0.15 : 0), 0, 1, 0.4))
        if (core) c = mixRgb(c, [1, 1, 1], 0.35)
        kit.col[i * 3] = c[0]; kit.col[i * 3 + 1] = c[1]; kit.col[i * 3 + 2] = c[2]
        kit.siz[i] = core ? 1.1 + tw * 1.4 : 0.55 + tw * 1.0
        seeds.push({ r: r, ang0: ang0, y0: y0, speed: speed, phase: phase })
      }
      kit.geo.attributes.aColor.needsUpdate = true
      kit.geo.attributes.aSize.needsUpdate = true
      stage.scene.add(kit.points)
      this.kit = kit; this.stage = stage; this.seeds = seeds
      const title = String(params.title ?? '').trim()
      if (title) {
        const family = host.fontFamily || 'sans-serif'
        const label = labelPlane(T, title, family, '#ffffff', 2.6, 0.65)
        label.mesh.position.set(0, -1.05, 0.35)
        stage.scene.add(label.mesh)
        this.label = label
      }
    },
    renderFrame(time) {
      const t = Math.max(0, time)
      const p = this.kit.pos, seeds = this.seeds
      const ct = Math.cos(this.tilt), st = Math.sin(this.tilt)
      for (let i = 0; i < seeds.length; i++) {
        const s = seeds[i]
        const a = s.ang0 + t * s.speed
        const x = Math.cos(a) * s.r
        const z0 = Math.sin(a) * s.r
        const y0 = s.y0 + Math.sin(t * 1.1 + s.phase) * 0.012
        p[i * 3] = x
        p[i * 3 + 1] = y0 * ct - z0 * st
        p[i * 3 + 2] = y0 * st + z0 * ct
      }
      this.kit.geo.attributes.position.needsUpdate = true
      const push = 1 - 0.16 * clampNum(t / Math.max(0.1, this.dur), 0, 1, 0)
      const fit = Math.max(0.45, Math.min(1, this.stage.aspect / 1.1))
      this.stage.camera.position.set(0, 0.05, 5.6 * push / fit)
      this.stage.camera.lookAt(0, 0, 0)
      this.kit.mat.uniforms.uAlpha.value = clampNum(t / 0.35, 0, 1, 1)
      if (this.label) this.label.mat.opacity = clampNum((t - 0.35) / 0.9, 0, 1, 0)
      this.stage.renderer.render(this.stage.scene, this.stage.camera)
    },
    dispose() {
      if (this.kit) { this.kit.geo.dispose(); this.kit.mat.dispose() }
      if (this.label) { this.label.geo.dispose(); this.label.mat.dispose(); this.label.tex.dispose() }
      this.stage?.renderer?.dispose?.()
      this.kit = null; this.stage = null; this.label = null
    },
  })
})()
`,rp=Q+`
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.params = params
      const rawShape = String(params.shape ?? 'knot')
      this.shape = ['knot', 'sphere', 'heart', 'helix'].indexOf(rawShape) >= 0 ? rawShape : 'knot'
      this.count = Math.round(clampNum(params.count, 4000, 60000, 20000))
      this.spin = clampNum(params.spin, 0, 2, 0.6)
      this.dur = clampNum(params.duration, 0.3, 20, 5)
      const rng = rngOf((Number(host.seed) || 0) * 2246822519 + 0x3c6e)
      const ca = hexRgb(params.accent), cb = hexRgb(params.accent2)
      const stage = makeStage(T, host)
      const kit = makeKit(T, host, this.count)
      const seeds = []
      for (let i = 0; i < this.count; i++) {
        let tx = 0, ty = 0, tz = 0
        if (this.shape === 'sphere') {
          const th = rng() * Math.PI * 2, u = rng() * 2 - 1
          const rad = Math.sqrt(Math.max(0, 1 - u * u))
          const rr = 0.82 + rng() * 0.12
          tx = Math.cos(th) * rad * rr; ty = u * rr; tz = Math.sin(th) * rad * rr
        } else if (this.shape === 'heart') {
          const th = rng() * Math.PI * 2
          const s = Math.sin(th)
          const hx = 16 * s * s * s / 17
          const hy = (13 * Math.cos(th) - 5 * Math.cos(2 * th) - 2 * Math.cos(3 * th) - Math.cos(4 * th)) / 17
          tx = hx * 0.95
          ty = hy * 0.95 + 0.05
          tz = (rng() * 2 - 1) * 0.34 * Math.max(0.18, 1 - Math.abs(hx) * 0.55)
        } else if (this.shape === 'helix') {
          const u = rng() * Math.PI * 4
          const y = (u / (Math.PI * 4) - 0.5) * 2.05
          if (rng() < 0.16) {
            const rr = rng() * 2 - 1
            tx = Math.cos(u) * 0.55 * rr; ty = y; tz = Math.sin(u) * 0.55 * rr
          } else {
            const ph = u + (rng() < 0.5 ? 0 : Math.PI)
            tx = Math.cos(ph) * 0.55; ty = y; tz = Math.sin(ph) * 0.55
          }
        } else {
          const u = rng() * Math.PI * 2
          const p = 2, q = 3
          const rr = 2 + Math.cos(q * u)
          tx = rr * Math.cos(p * u) * 0.34
          ty = rr * Math.sin(p * u) * 0.34
          tz = -Math.sin(q * u) * 0.34
          const jx = rng() + rng() + rng() - 1.5
          const jy = rng() + rng() + rng() - 1.5
          const jz = rng() + rng() + rng() - 1.5
          tx += jx * 0.09; ty += jy * 0.09; tz += jz * 0.09
        }
        const su = rng() * 2 - 1, sth = rng() * Math.PI * 2
        const srad = Math.sqrt(Math.max(0, 1 - su * su))
        const sdist = 2.3 + rng() * 2.4
        const sx = Math.cos(sth) * srad * sdist
        const sy = su * sdist
        const sz = Math.sin(sth) * srad * sdist
        const phase = rng() * Math.PI * 2
        const delay = rng() * 0.5
        const tw = rng()
        const c = mixRgb(ca, cb, clampNum(rng() * 0.7 + 0.15, 0, 1, 0.4))
        kit.col[i * 3] = c[0]; kit.col[i * 3 + 1] = c[1]; kit.col[i * 3 + 2] = c[2]
        kit.siz[i] = 0.65 + tw * 1.05
        seeds.push({ tx: tx, ty: ty, tz: tz, sx: sx, sy: sy, sz: sz, phase: phase, delay: delay })
      }
      kit.geo.attributes.aColor.needsUpdate = true
      kit.geo.attributes.aSize.needsUpdate = true
      stage.scene.add(kit.points)
      this.kit = kit; this.stage = stage; this.seeds = seeds
    },
    renderFrame(time) {
      const t = Math.max(0, time)
      const p = this.kit.pos, seeds = this.seeds
      const twist = t * this.spin * 0.75 + 0.35
      const cy = Math.cos(twist), sy = Math.sin(twist)
      const enterDur = Math.min(1.6, Math.max(0.6, this.dur * 0.35))
      for (let i = 0; i < seeds.length; i++) {
        const s = seeds[i]
        const k = clampNum((t - s.delay * enterDur * 0.6) / (enterDur * 0.75), 0, 1, 0)
        const e = 1 - Math.pow(1 - k, 3)
        const wobble = Math.sin(t * 1.2 + s.phase) * 0.016
        const tx = s.tx * cy + s.tz * sy
        const ty = s.ty + wobble
        const tz = -s.tx * sy + s.tz * cy
        const drift = 0.04 * (1 - e)
        p[i * 3] = s.sx + (tx - s.sx) * e + Math.sin(t * 1.7 + s.phase) * drift
        p[i * 3 + 1] = s.sy + (ty - s.sy) * e + Math.cos(t * 1.4 + s.phase) * drift
        p[i * 3 + 2] = s.sz + (tz - s.sz) * e
      }
      this.kit.geo.attributes.position.needsUpdate = true
      this.kit.mat.uniforms.uAlpha.value = clampNum(t / 0.2, 0, 1, 1)
      const fit = Math.max(0.45, Math.min(1, this.stage.aspect / 1.1))
      this.stage.camera.position.set(0, 0.55, 5.7 / fit)
      this.stage.camera.lookAt(0, 0, 0)
      this.stage.renderer.render(this.stage.scene, this.stage.camera)
    },
    dispose() {
      if (this.kit) { this.kit.geo.dispose(); this.kit.mat.dispose() }
      this.stage?.renderer?.dispose?.()
      this.kit = null; this.stage = null
    },
  })
})()
`,ip=Q+`
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.params = params
      this.count = Math.round(clampNum(params.count, 4000, 60000, 20000))
      this.dur = clampNum(params.duration, 0.5, 4, 1.6)
      const rng = rngOf((Number(host.seed) || 0) * 3266489917 + 0x7f4a)
      const ca = hexRgb(params.accent), cb = hexRgb(params.accent2)
      const stage = makeStage(T, host)
      const kit = makeKit(T, host, this.count)
      const seeds = []
      for (let i = 0; i < this.count; i++) {
        const u = rng() * 2 - 1, th = rng() * Math.PI * 2
        const rad = Math.sqrt(Math.max(0, 1 - u * u))
        const dx = Math.cos(th) * rad, dy = u, dz = Math.sin(th) * rad
        const dist = 0.55 + Math.pow(rng(), 0.7) * 1.85
        const phase = rng() * Math.PI * 2
        const tw = rng()
        const c = mixRgb(ca, cb, clampNum(rng() * 0.7 + 0.15, 0, 1, 0.4))
        kit.col[i * 3] = c[0]; kit.col[i * 3 + 1] = c[1]; kit.col[i * 3 + 2] = c[2]
        kit.siz[i] = 0.7 + tw * 1.35
        seeds.push({ dx: dx, dy: dy, dz: dz, dist: dist, phase: phase })
      }
      kit.geo.attributes.aColor.needsUpdate = true
      kit.geo.attributes.aSize.needsUpdate = true
      stage.scene.add(kit.points)
      this.kit = kit; this.stage = stage; this.seeds = seeds
      this.rings = []
      if (params.rings !== false) {
        for (let j = 0; j < 2; j++) {
          const geo = new T.RingGeometry(0.93, 1.0, 96)
          const mat = new T.MeshBasicMaterial({
            color: new T.Color(j === 0 ? String(params.accent || '#22d3ee') : String(params.accent2 || '#a855f7')),
            transparent: true, opacity: 0, side: T.DoubleSide, depthWrite: false, depthTest: false,
            blending: T.AdditiveBlending, toneMapped: false,
          })
          const mesh = new T.Mesh(geo, mat)
          mesh.frustumCulled = false
          stage.scene.add(mesh)
          this.rings.push({ mesh: mesh, geo: geo, mat: mat, delay: j * 0.14 })
        }
      }
      if (params.flare !== false) {
        const cv = new OffscreenCanvas(256, 256)
        const ctx = cv.getContext('2d')
        const grad = ctx.createRadialGradient(128, 128, 0, 128, 128, 128)
        const c0 = hexRgb(params.accent), c1 = hexRgb(params.accent2)
        const rgba = function (c, a) { return 'rgba(' + Math.round(c[0] * 255) + ',' + Math.round(c[1] * 255) + ',' + Math.round(c[2] * 255) + ',' + a + ')' }
        grad.addColorStop(0, rgba([1, 1, 1], 1))
        grad.addColorStop(0.22, rgba(c0, 0.85))
        grad.addColorStop(0.55, rgba(c1, 0.25))
        grad.addColorStop(1, rgba(c1, 0))
        ctx.fillStyle = grad
        ctx.fillRect(0, 0, 256, 256)
        const tex = new T.CanvasTexture(cv)
        if ('SRGBColorSpace' in T) tex.colorSpace = T.SRGBColorSpace
        tex.needsUpdate = true
        const geo = new T.PlaneGeometry(2.4, 2.4)
        const mat = new T.MeshBasicMaterial({
          map: tex, transparent: true, opacity: 0, depthWrite: false, depthTest: false,
          blending: T.AdditiveBlending, toneMapped: false,
        })
        const mesh = new T.Mesh(geo, mat)
        mesh.frustumCulled = false
        stage.scene.add(mesh)
        this.flare = { mesh: mesh, geo: geo, mat: mat, tex: tex }
      }
    },
    renderFrame(time) {
      const t = Math.max(0, time)
      const p = this.kit.pos, seeds = this.seeds
      const prog = clampNum(t / this.dur, 0, 1, 0)
      const growth = 1 - Math.exp(-4.6 * prog)
      for (let i = 0; i < seeds.length; i++) {
        const s = seeds[i]
        const r = growth * s.dist * 2.25
        const spark = 1 + Math.sin(t * 8 + s.phase) * 0.03
        p[i * 3] = s.dx * r * spark
        p[i * 3 + 1] = s.dy * r * spark
        p[i * 3 + 2] = s.dz * r * spark
      }
      this.kit.geo.attributes.position.needsUpdate = true
      this.kit.mat.uniforms.uAlpha.value = clampNum(1 - Math.max(0, prog - 0.72) / 0.28, 0, 1, 1)
      for (let j = 0; j < this.rings.length; j++) {
        const ring = this.rings[j]
        const rp = clampNum((t - ring.delay) / (this.dur * 0.85), 0, 1, 0)
        const ease = 1 - Math.pow(1 - rp, 2.4)
        ring.mesh.scale.setScalar(0.18 + 3.5 * ease)
        ring.mesh.rotation.z = j * 0.65 + t * 0.18
        ring.mat.opacity = (1 - rp) * (1 - rp) * 0.85
      }
      if (this.flare) {
        const flash = Math.exp(-t * 5.2 / Math.max(0.4, this.dur * 0.45))
        this.flare.mesh.scale.setScalar(0.75 + (1 - flash) * 0.95)
        this.flare.mat.opacity = flash * 0.95
      }
      const fit = Math.max(0.45, Math.min(1, this.stage.aspect / 1.1))
      this.stage.camera.position.set(0, 0, 5.8 * (1 + 0.08 * growth) / fit)
      this.stage.camera.lookAt(0, 0, 0)
      this.stage.renderer.render(this.stage.scene, this.stage.camera)
    },
    dispose() {
      if (this.kit) { this.kit.geo.dispose(); this.kit.mat.dispose() }
      for (const ring of this.rings ?? []) { ring.geo.dispose(); ring.mat.dispose() }
      if (this.flare) { this.flare.geo.dispose(); this.flare.mat.dispose(); this.flare.tex.dispose() }
      this.stage?.renderer?.dispose?.()
      this.kit = null; this.stage = null; this.rings = []; this.flare = null
    },
  })
})()
`,ap=Q+`
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      const family = host.fontFamily
      if (!family) throw new Error('project font is not loaded for this motion component')
      this.params = params
      const text = String(params.text ?? 'VIVAT').trim() || 'VIVAT'
      const subline = String(params.subline ?? '').trim()
      this.count = Math.round(clampNum(params.count, 4000, 60000, 24000))
      this.dur = clampNum(params.duration, 0.5, 10, 4)
      const cw = 1200, ch = 600, maxW = cw * 0.86
      const cv = new OffscreenCanvas(cw, ch)
      const ctx = cv.getContext('2d')
      ctx.clearRect(0, 0, cw, ch)
      ctx.fillStyle = '#fff'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      let fs = 260
      ctx.font = '800 ' + fs + 'px ' + family
      const mm = ctx.measureText(text)
      if (mm.width > maxW) { fs = Math.max(80, Math.floor(fs * maxW / mm.width)); ctx.font = '800 ' + fs + 'px ' + family }
      ctx.fillText(text, cw / 2, subline ? ch * 0.43 : ch * 0.5, maxW)
      if (subline) {
        let sfs = 92
        ctx.font = '600 ' + sfs + 'px ' + family
        const sm = ctx.measureText(subline)
        if (sm.width > maxW * 0.9) { sfs = Math.max(36, Math.floor(sfs * maxW * 0.9 / sm.width)); ctx.font = '600 ' + sfs + 'px ' + family }
        ctx.globalAlpha = 0.85
        ctx.fillText(subline, cw / 2, ch * 0.72, maxW * 0.9)
      }
      const data = ctx.getImageData(0, 0, cw, ch).data
      const pts = []
      const step = 2
      for (let y = 0; y < ch; y += step) {
        for (let x = 0; x < cw; x += step) {
          if (data[(y * cw + x) * 4 + 3] > 70) pts.push([(x / cw) * 2 - 1, -((y / ch) * 2 - 1)])
        }
      }
      if (pts.length === 0) {
        for (let i = 0; i < 400; i++) {
          const a = i / 400 * Math.PI * 2
          pts.push([Math.cos(a) * 0.8, Math.sin(a) * 0.4])
        }
      }
      const rng = rngOf((Number(host.seed) || 0) * 668265263 + 0x1d3a)
      const ca = hexRgb(params.accent), cb = hexRgb(params.accent2)
      const stage = makeStage(T, host)
      const kit = makeKit(T, host, this.count)
      const seeds = []
      for (let i = 0; i < this.count; i++) {
        const pick = pts[Math.floor(rng() * pts.length)]
        const tx = pick[0] * 1.78 + (rng() - 0.5) * 0.028
        const ty = pick[1] * 0.92 + (rng() - 0.5) * 0.028
        const tz = (rng() - 0.5) * 0.2
        const su = rng() * 2 - 1, sth = rng() * Math.PI * 2
        const srad = Math.sqrt(Math.max(0, 1 - su * su))
        const sdist = 2.3 + rng() * 2.5
        const sx = Math.cos(sth) * srad * sdist
        const sy = su * sdist
        const sz = Math.sin(sth) * srad * sdist
        const phase = rng() * Math.PI * 2
        const delay = rng() * 0.55
        const tw = rng()
        const c = mixRgb(ca, cb, clampNum((tx + 1.8) / 3.6 * 0.7 + rng() * 0.3, 0, 1, 0.4))
        kit.col[i * 3] = c[0]; kit.col[i * 3 + 1] = c[1]; kit.col[i * 3 + 2] = c[2]
        kit.siz[i] = 0.65 + tw * 1.05
        seeds.push({ tx: tx, ty: ty, tz: tz, sx: sx, sy: sy, sz: sz, phase: phase, delay: delay })
      }
      kit.geo.attributes.aColor.needsUpdate = true
      kit.geo.attributes.aSize.needsUpdate = true
      stage.scene.add(kit.points)
      this.kit = kit; this.stage = stage; this.seeds = seeds
      const tan = Math.tan(20 * Math.PI / 180)
      this.baseZ = Math.max(3.8, 3.6 / (0.78 * 2 * tan * Math.max(0.2, stage.aspect)))
    },
    renderFrame(time) {
      const t = Math.max(0, time)
      const p = this.kit.pos, seeds = this.seeds
      const enterDur = Math.min(1.4, Math.max(0.5, this.dur * 0.4))
      const exit = clampNum((t - this.dur * 0.84) / Math.max(0.05, this.dur * 0.16), 0, 1, 0)
      const rotY = Math.sin(t * 0.45) * 0.14 + t * 0.06
      const cy = Math.cos(rotY), sy = Math.sin(rotY)
      for (let i = 0; i < seeds.length; i++) {
        const s = seeds[i]
        const k = clampNum((t - s.delay) / (enterDur * 0.82), 0, 1, 0)
        const e = 1 - Math.pow(1 - k, 3)
        const wob = Math.sin(t * 1.25 + s.phase) * 0.03
        const br = 1 + Math.sin(t * 1.8 + s.phase * 0.5) * 0.015
        const tx = (s.tx * cy + s.tz * sy) * br
        const ty = s.ty * br + wob
        const tz = (-s.tx * sy + s.tz * cy) * br
        let x = s.sx + (tx - s.sx) * e + Math.sin(t * 1.1 + s.phase) * 0.025 * (1 - e)
        let y = s.sy + (ty - s.sy) * e + Math.cos(t * 1.3 + s.phase) * 0.025 * (1 - e)
        let z = s.sz + (tz - s.sz) * e
        if (exit > 0) {
          const push = 1 + exit * 1.3
          x *= push; y *= push; z *= push
        }
        p[i * 3] = x; p[i * 3 + 1] = y; p[i * 3 + 2] = z
      }
      this.kit.geo.attributes.position.needsUpdate = true
      this.kit.mat.uniforms.uAlpha.value = clampNum((t - 0.05) / 0.25, 0, 1, 1) * (1 - exit)
      const fit = Math.min(1, 0.95 + 0.05 * clampNum(t / Math.max(0.1, this.dur), 0, 1, 0))
      this.stage.camera.position.set(0, 0, this.baseZ * fit)
      this.stage.camera.lookAt(0, 0, 0)
      this.stage.renderer.render(this.stage.scene, this.stage.camera)
    },
    dispose() {
      if (this.kit) { this.kit.geo.dispose(); this.kit.mat.dispose() }
      this.stage?.renderer?.dispose?.()
      this.kit = null; this.stage = null
    },
  })
})()
`,op={"builtin/album-card":{manifest:ff,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.cover = null
    if (params.cover && typeof host.loadImage === 'function') {
      try { this.cover = await host.loadImage(String(params.cover)) } catch (_) { this.cover = null }
    }
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#f472b6')
    const style = String(p.style ?? 'vinyl')
    const dur = Math.max(0.5, Number(p.duration ?? 5))
    const loop = (time % dur) / dur
    const title = String(p.title ?? '').trim()
    const artist = String(p.artist ?? '').trim()
    const cover = this.cover
    const alphaIn = easeOut(clamp(time / 0.45))
    const drawCover = function (x, y, w, h, r) {
      ctx.save()
      ctx.shadowColor = 'rgba(0,0,0,0.45)'
      ctx.shadowBlur = h * 0.08
      ctx.shadowOffsetY = h * 0.03
      ctx.beginPath()
      ctx.roundRect(x, y, w, h, r)
      ctx.fillStyle = '#111827'
      ctx.fill()
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
      ctx.shadowOffsetY = 0
      ctx.beginPath()
      ctx.roundRect(x, y, w, h, r)
      ctx.clip()
      if (cover) {
        const fit = Math.max(w / cover.width, h / cover.height)
        const dw = cover.width * fit
        const dh = cover.height * fit
        ctx.drawImage(cover, x + (w - dw) / 2, y + (h - dh) / 2, dw, dh)
      } else {
        const g = ctx.createLinearGradient(x, y, x + w, y + h)
        g.addColorStop(0, '#1e293b')
        g.addColorStop(1, accent)
        ctx.fillStyle = g
        ctx.fillRect(x, y, w, h)
        ctx.fillStyle = 'rgba(255,255,255,0.85)'
        ctx.font = '700 ' + Math.round(h * 0.12) + 'px ' + family
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText('ALBUM', x + w / 2, y + h / 2)
      }
      ctx.restore()
      ctx.lineWidth = Math.max(1, h * 0.01)
      ctx.strokeStyle = 'rgba(255,255,255,0.16)'
      ctx.beginPath()
      ctx.roundRect(x, y, w, h, r)
      ctx.stroke()
    }
    const drawVinyl = function (cx, cy, r) {
      ctx.save()
      ctx.translate(cx, cy)
      ctx.rotate(time * 0.9)
      const g = ctx.createRadialGradient(0, 0, r * 0.1, 0, 0, r)
      g.addColorStop(0, '#1f2937')
      g.addColorStop(1, '#030712')
      ctx.fillStyle = g
      ctx.beginPath()
      ctx.arc(0, 0, r, 0, Math.PI * 2)
      ctx.fill()
      ctx.strokeStyle = 'rgba(255,255,255,0.08)'
      ctx.lineWidth = Math.max(1, r * 0.015)
      for (let i = 1; i <= 5; i++) {
        ctx.beginPath()
        ctx.arc(0, 0, r * (0.45 + i * 0.09), 0, Math.PI * 2)
        ctx.stroke()
      }
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.arc(0, 0, r * 0.3, 0, Math.PI * 2)
      ctx.fill()
      ctx.fillStyle = '#0b1220'
      ctx.beginPath()
      ctx.arc(0, 0, r * 0.06, 0, Math.PI * 2)
      ctx.fill()
      ctx.restore()
    }
    const drawBars = function (x, y, w, h, count) {
      for (let i = 0; i < count; i++) {
        const t = (i + 1) * 12.9898
        const ph = t - Math.floor(t)
        const lv = clamp(0.2 + 0.55 * Math.abs(Math.sin(time * 2.4 + i * 0.55 + ph * 1.3)) * (0.5 + 0.5 * Math.abs(Math.sin(time * 1.3 + i * 0.21))))
        const bw = w / count * 0.55
        const bh = Math.max(3, h * lv)
        const bx = x + i * (w / count) + (w / count - bw) / 2
        ctx.fillStyle = i / count <= loop ? accent : 'rgba(255,255,255,0.24)'
        ctx.beginPath()
        ctx.roundRect(bx, y + (h - bh) / 2, bw, bh, bw / 2)
        ctx.fill()
      }
    }
    const fitText = function (text, size, weight, maxW) {
      let s = size
      ctx.font = weight + ' ' + s + 'px ' + family
      while (s > 11 && ctx.measureText(text).width > maxW) {
        s = Math.round(s * 0.93)
        ctx.font = weight + ' ' + s + 'px ' + family
      }
      return s
    }
    ctx.save()
    ctx.globalAlpha = alphaIn
    ctx.translate(0, (1 - alphaIn) * H * 0.04)
    const landscape = W >= H * 1.05
    if (landscape) {
      const size = Math.min(H * 0.6, W * 0.32)
      const leftX = W * 0.08
      const top = H * 0.5 - size / 2
      if (style === 'vinyl') drawVinyl(leftX + size * 0.86 + Math.sin(time * 0.8) * size * 0.012, H * 0.5, size * 0.34)
      drawCover(leftX, top, size, size, size * 0.06)
      const textX = leftX + size + (style === 'vinyl' ? size * 0.34 : W * 0.045)
      const maxTextW = W - textX - W * 0.08
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      const titleSize = fitText(title || ' ', Math.max(20, Math.round(H * 0.075)), '800', maxTextW)
      ctx.fillStyle = '#ffffff'
      ctx.fillText(title, textX, H * 0.34)
      const artistSize = fitText(artist || ' ', Math.max(13, Math.round(H * 0.042)), '500', maxTextW)
      ctx.fillStyle = 'rgba(255,255,255,0.66)'
      ctx.fillText(artist, textX, H * 0.34 + titleSize * 0.95)
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(textX, H * 0.34 + titleSize * 0.95 + artistSize * 0.95, Math.min(maxTextW * 0.2, 120), Math.max(3, H * 0.005), 3)
      ctx.fill()
      const waveY = H * 0.62
      drawBars(textX, waveY, Math.min(maxTextW, W * 0.34), H * 0.11, style === 'bars' ? 26 : 18)
      const trackY = H * 0.78
      const trackW = Math.min(maxTextW, W * 0.34)
      ctx.fillStyle = 'rgba(255,255,255,0.16)'
      ctx.beginPath()
      ctx.roundRect(textX, trackY, trackW, Math.max(4, H * 0.007), 4)
      ctx.fill()
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(textX, trackY, Math.max(4, trackW * loop), Math.max(4, H * 0.007), 4)
      ctx.fill()
      ctx.beginPath()
      ctx.arc(textX + trackW * loop, trackY + Math.max(2, H * 0.0035), Math.max(5, H * 0.011), 0, Math.PI * 2)
      ctx.fill()
    } else {
      const size = Math.min(W * 0.56, H * 0.3)
      const leftX = W * 0.5 - size / 2 - (style === 'vinyl' ? size * 0.1 : 0)
      const top = H * 0.14
      if (style === 'vinyl') drawVinyl(leftX + size * 0.86, top + size * 0.5, size * 0.33)
      drawCover(leftX, top, size, size, size * 0.06)
      const textY = top + size + H * 0.09
      const maxW = W * 0.78
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      const titleSize = fitText(title || ' ', Math.max(20, Math.round(H * 0.042)), '800', maxW)
      ctx.fillStyle = '#ffffff'
      ctx.fillText(title, W / 2, textY)
      ctx.fillStyle = 'rgba(255,255,255,0.66)'
      ctx.font = '500 ' + Math.round(titleSize * 0.56) + 'px ' + family
      ctx.fillText(artist, W / 2, textY + titleSize * 0.95)
      const waveY = textY + titleSize * 1.9
      drawBars(W * 0.12, waveY, W * 0.76, H * 0.09, style === 'bars' ? 24 : 18)
      const trackY = waveY + H * 0.115
      ctx.fillStyle = 'rgba(255,255,255,0.16)'
      ctx.beginPath()
      ctx.roundRect(W * 0.12, trackY, W * 0.76, Math.max(4, H * 0.004), 4)
      ctx.fill()
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(W * 0.12, trackY, Math.max(4, W * 0.76 * loop), Math.max(4, H * 0.004), 4)
      ctx.fill()
    }
    ctx.restore()
  },
  dispose() {
    if (this.cover && typeof this.cover.close === 'function') this.cover.close()
    this.cover = null
  },
})
`},"builtin/annotation-callout":{manifest:tf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#f59e0b')
    const label = String(p.label ?? '').trim()
    const tx = W * clamp(Number(p.targetX ?? 0.5))
    const ty = H * clamp(Number(p.targetY ?? 0.4))
    const unit = Math.min(W, H)
    const R = unit * 0.085 * Math.max(0.5, Number(p.size ?? 1))
    const enter = clamp(time / 0.5)
    const ringScale = 0.55 + 0.45 * back(enter)
    ctx.save()
    ctx.globalAlpha = easeOut(clamp(time / 0.25))
    ctx.strokeStyle = accent
    ctx.lineWidth = Math.max(3, unit * 0.009)
    ctx.shadowColor = accent
    ctx.shadowBlur = unit * 0.02
    ctx.beginPath()
    ctx.arc(tx, ty, R * ringScale, 0, Math.PI * 2)
    ctx.stroke()
    ctx.shadowBlur = 0
    if (time > 0.5) {
      const pulse = ((time - 0.5) % 1.3) / 1.3
      ctx.globalAlpha = easeOut(clamp(time / 0.3)) * (1 - pulse) * 0.55
      ctx.lineWidth = Math.max(2, unit * 0.006)
      ctx.beginPath()
      ctx.arc(tx, ty, R * (1 + 0.35 * pulse), 0, Math.PI * 2)
      ctx.stroke()
    }
    ctx.restore()
    if (label) {
      const labelSize = Math.max(15, Math.round(unit * 0.046))
      ctx.font = '700 ' + labelSize + 'px ' + family
      const padX = labelSize * 0.75
      const padY = labelSize * 0.42
      const pillW = ctx.measureText(label).width + padX * 2
      const pillH = labelSize + padY * 2
      const goRight = tx < W * 0.56
      const goDown = ty < H * 0.55
      let px = goRight ? tx + R * 1.35 : tx - R * 1.35 - pillW
      let py = goDown ? ty + R * 0.9 : ty - R * 0.9 - pillH
      px = Math.max(W * 0.04, Math.min(W * 0.96 - pillW, px))
      py = Math.max(H * 0.06, Math.min(H * 0.94 - pillH, py))
      const pillCx = px + pillW / 2
      const pillCy = py + pillH / 2
      const edgeX = px + (goRight ? 0 : pillW)
      const edgeY = py + (goDown ? 0 : pillH)
      const ang = Math.atan2(ty - edgeY, tx - edgeX)
      const startX = edgeX + Math.cos(ang) * Math.min(10, pillH * 0.18)
      const startY = edgeY + Math.sin(ang) * Math.min(10, pillH * 0.18)
      const endX = tx - Math.cos(ang) * (R + labelSize * 0.25)
      const endY = ty - Math.sin(ang) * (R + labelSize * 0.25)
      const lineProg = easeOut(clamp((time - 0.3) / 0.5))
      if (lineProg > 0) {
        ctx.save()
        ctx.strokeStyle = accent
        ctx.fillStyle = accent
        ctx.lineWidth = Math.max(2.5, labelSize * 0.14)
        ctx.lineCap = 'round'
        ctx.beginPath()
        ctx.moveTo(startX, startY)
        ctx.lineTo(startX + (endX - startX) * lineProg, startY + (endY - startY) * lineProg)
        ctx.stroke()
        if (lineProg > 0.75) {
          const ah = labelSize * 0.62
          const drawAng = Math.atan2(endY - startY, endX - startX)
          ctx.beginPath()
          ctx.moveTo(endX, endY)
          ctx.lineTo(endX - Math.cos(drawAng - 0.45) * ah, endY - Math.sin(drawAng - 0.45) * ah)
          ctx.lineTo(endX - Math.cos(drawAng + 0.45) * ah, endY - Math.sin(drawAng + 0.45) * ah)
          ctx.closePath()
          ctx.fill()
        }
        ctx.restore()
      }
      const pillProg = easeOut(clamp((time - 0.45) / 0.4))
      if (pillProg > 0) {
        ctx.save()
        ctx.globalAlpha = pillProg
        ctx.translate(0, (1 - pillProg) * labelSize * 0.5)
        ctx.fillStyle = accent
        ctx.beginPath()
        ctx.roundRect(px, py, pillW, pillH, pillH * 0.3)
        ctx.fill()
        ctx.font = '700 ' + labelSize + 'px ' + family
        ctx.fillStyle = '#111827'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(label, pillCx, pillCy + labelSize * 0.04)
        ctx.restore()
      }
    }
  },
  dispose() {},
})
`},"builtin/bar-chart":{manifest:xd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const unit = String(p.unit ?? '')
    const duration = Math.max(0.2, Number(p.duration ?? 1.6))
    const showValues = p.showValues !== false
    const toNum = function (raw) {
      let s = ''
      const str = String(raw ?? '')
      for (let i = 0; i < str.length; i++) {
        const c = str[i]
        if ((c >= '0' && c <= '9') || c === '.' || c === '-') s += c
      }
      const n = Number(s)
      return isFinite(n) ? n : 0
    }
    const rows = []
    const lines = String(p.data ?? '').split('\\n')
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const sep = trimmed.indexOf('|')
      const label = sep >= 0 ? trimmed.slice(0, sep).trim() : ''
      const value = Math.max(0, sep >= 0 ? toNum(trimmed.slice(sep + 1)) : toNum(trimmed))
      rows.push({ label: label, value: value })
      if (rows.length >= 10) break
    }
    if (rows.length === 0) return
    let maxVal = 0
    for (const r of rows) maxVal = Math.max(maxVal, r.value)
    if (maxVal <= 0) maxVal = 1
    const title = String(p.title ?? '')
    const alphaIn = easeOut(clamp(time / 0.35))
    ctx.save()
    ctx.globalAlpha = alphaIn
    if (title) {
      const titleSize = Math.max(18, Math.round(H * 0.058))
      ctx.fillStyle = accent
      ctx.fillRect(W * 0.1, H * 0.135, Math.max(4, titleSize * 0.16), titleSize * 0.86)
      ctx.font = '700 ' + titleSize + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(title, W * 0.1 + titleSize * 0.45, H * 0.18)
    }
    const x0 = W * 0.11
    const x1 = W * 0.89
    const yTop = H * 0.31
    const yBot = H * 0.79
    const chartW = x1 - x0
    const chartH = yBot - yTop
    ctx.lineWidth = Math.max(1, H * 0.0018)
    for (let g = 0; g <= 4; g++) {
      const gy = yTop + chartH * g / 4
      ctx.strokeStyle = g === 4 ? 'rgba(255,255,255,0.35)' : 'rgba(255,255,255,0.1)'
      ctx.beginPath()
      ctx.moveTo(x0, gy)
      ctx.lineTo(x1, gy)
      ctx.stroke()
    }
    const n = rows.length
    const slot = chartW / n
    const barW = Math.min(slot * 0.56, chartW * 0.16)
    const labelSize = Math.max(11, Math.round(H * 0.034))
    const valueSize = Math.max(12, Math.round(H * 0.04))
    ctx.textAlign = 'center'
    for (let i = 0; i < n; i++) {
      const row = rows[i]
      const delay = i * 0.07
      const prog = easeOut(clamp((time - delay) / duration))
      const cx = x0 + slot * (i + 0.5)
      const fullH = chartH * 0.92 * (row.value / maxVal)
      const barH = Math.max(0, fullH * prog)
      const bx = cx - barW / 2
      const by = yBot - barH
      if (barH > 1) {
        const grad = ctx.createLinearGradient(0, by, 0, yBot)
        grad.addColorStop(0, accent)
        grad.addColorStop(1, 'rgba(255,255,255,0.18)')
        ctx.fillStyle = grad
        ctx.beginPath()
        ctx.roundRect(bx, by, barW, barH, Math.min(barW * 0.18, 10))
        ctx.fill()
        ctx.fillStyle = 'rgba(255,255,255,0.28)'
        ctx.beginPath()
        ctx.roundRect(bx, by, barW, Math.min(barH, barW * 0.12), Math.min(barW * 0.06, 6))
        ctx.fill()
      }
      if (showValues) {
        ctx.font = '700 ' + valueSize + 'px ' + family
        ctx.fillStyle = '#ffffff'
        ctx.textBaseline = 'bottom'
        ctx.globalAlpha = alphaIn * clamp(prog * 1.5)
        const shown = Math.round(row.value * prog)
        ctx.fillText(String(shown) + unit, cx, by - valueSize * 0.25)
        ctx.globalAlpha = alphaIn
      }
      if (row.label) {
        let ls = labelSize
        ctx.font = '500 ' + ls + 'px ' + family
        while (ls > 9 && ctx.measureText(row.label).width > slot * 0.92) {
          ls = Math.round(ls * 0.92)
          ctx.font = '500 ' + ls + 'px ' + family
        }
        ctx.fillStyle = 'rgba(255,255,255,0.75)'
        ctx.textBaseline = 'top'
        ctx.fillText(row.label, cx, yBot + H * 0.018)
      }
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/before-after":{manifest:mf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    const load = async function (ref) {
      if (!ref || typeof host.loadImage !== 'function') return null
      try { return await host.loadImage(String(ref)) } catch (_) { return null }
    }
    this.beforeImg = await load(params.before)
    this.afterImg = await load(params.after)
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const smooth = function (t) { return t * t * (3 - 2 * t) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#ffffff')
    const mode = String(p.mode ?? 'wipe')
    const dir = String(p.direction ?? 'left-to-right')
    const dur = Math.max(0.2, Number(p.duration ?? 3))
    const k = smooth(clamp(time / dur))
    const drawCover = function (img, fallbackA, fallbackB, label) {
      if (img) {
        const fit = Math.max(W / img.width, H / img.height)
        const dw = img.width * fit
        const dh = img.height * fit
        ctx.drawImage(img, (W - dw) / 2, (H - dh) / 2, dw, dh)
      } else {
        const g = ctx.createLinearGradient(0, 0, W, H)
        g.addColorStop(0, fallbackA)
        g.addColorStop(1, fallbackB)
        ctx.fillStyle = g
        ctx.fillRect(0, 0, W, H)
        ctx.fillStyle = 'rgba(255,255,255,0.85)'
        ctx.font = '800 ' + Math.round(Math.min(W, H) * 0.09) + 'px ' + family
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(label, W / 2, H / 2)
      }
    }
    drawCover(this.beforeImg, '#334155', '#0f172a', 'BEFORE')
    ctx.save()
    if (dir === 'left-to-right') {
      ctx.beginPath()
      ctx.rect(0, 0, W * k, H)
    } else if (dir === 'right-to-left') {
      ctx.beginPath()
      ctx.rect(W * (1 - k), 0, W * k, H)
    } else {
      ctx.beginPath()
      ctx.rect(0, 0, W, H * k)
    }
    ctx.clip()
    drawCover(this.afterImg, '#0ea5e9', '#7c3aed', 'AFTER')
    ctx.restore()
    const horizontal = dir !== 'top-to-bottom'
    const edge = dir === 'left-to-right' ? W * k : dir === 'right-to-left' ? W * (1 - k) : H * k
    if (mode === 'slider' || k > 0.02) {
      ctx.save()
      ctx.strokeStyle = 'rgba(255,255,255,0.9)'
      ctx.lineWidth = Math.max(2, Math.min(W, H) * 0.0035)
      ctx.shadowColor = 'rgba(0,0,0,0.5)'
      ctx.shadowBlur = 8
      ctx.beginPath()
      if (horizontal) {
        ctx.moveTo(edge, 0)
        ctx.lineTo(edge, H)
      } else {
        ctx.moveTo(0, edge)
        ctx.lineTo(W, edge)
      }
      ctx.stroke()
      ctx.restore()
      if (mode === 'slider') {
        const r = Math.max(14, Math.min(W, H) * 0.04)
        const hx = horizontal ? edge : W / 2
        const hy = horizontal ? H / 2 : edge
        ctx.save()
        ctx.fillStyle = accent
        ctx.shadowColor = 'rgba(0,0,0,0.45)'
        ctx.shadowBlur = 12
        ctx.beginPath()
        ctx.arc(hx, hy, r, 0, Math.PI * 2)
        ctx.fill()
        ctx.shadowColor = 'transparent'
        ctx.shadowBlur = 0
        ctx.strokeStyle = '#0f172a'
        ctx.lineWidth = Math.max(2, r * 0.14)
        ctx.lineCap = 'round'
        ctx.lineJoin = 'round'
        const s = r * 0.36
        ctx.beginPath()
        ctx.moveTo(hx - s * 0.5, hy - s)
        ctx.lineTo(hx - s * 1.3, hy)
        ctx.lineTo(hx - s * 0.5, hy + s)
        ctx.moveTo(hx + s * 0.5, hy - s)
        ctx.lineTo(hx + s * 1.3, hy)
        ctx.lineTo(hx + s * 0.5, hy + s)
        ctx.stroke()
        ctx.restore()
      }
    }
    if (p.showLabels !== false) {
      const labelSize = Math.max(12, Math.round(Math.min(W, H) * 0.042))
      const padX = labelSize * 0.75
      const padY = labelSize * 0.4
      const drawLabel = function (text, x, y, rightAlign) {
        if (!text) return
        ctx.save()
        ctx.font = '700 ' + labelSize + 'px ' + family
        const tw = ctx.measureText(text).width
        const bw = tw + padX * 2
        const bh = labelSize + padY * 2
        const bx = rightAlign ? x - bw : x
        const by = y
        ctx.fillStyle = 'rgba(15,23,42,0.72)'
        ctx.beginPath()
        ctx.roundRect(bx, by, bw, bh, bh * 0.3)
        ctx.fill()
        ctx.lineWidth = Math.max(1, labelSize * 0.06)
        ctx.strokeStyle = 'rgba(255,255,255,0.25)'
        ctx.stroke()
        ctx.fillStyle = '#ffffff'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(text, bx + padX, by + bh / 2 + labelSize * 0.03)
        ctx.restore()
      }
      const margin = Math.min(W, H) * 0.05
      const beforeLabel = String(p.beforeLabel ?? '').trim()
      const afterLabel = String(p.afterLabel ?? '').trim()
      if (dir === 'right-to-left') {
        drawLabel(beforeLabel, margin, margin, false)
        drawLabel(afterLabel, W - margin, margin, true)
      } else {
        drawLabel(beforeLabel, margin, margin, false)
        drawLabel(afterLabel, W - margin, margin, true)
      }
    }
  },
  dispose() {
    if (this.beforeImg && typeof this.beforeImg.close === 'function') this.beforeImg.close()
    if (this.afterImg && typeof this.afterImg.close === 'function') this.afterImg.close()
    this.beforeImg = null
    this.afterImg = null
  },
})
`},"builtin/chapter-card":{manifest:yf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.bg = null
    if (params.background && typeof host.loadImage === 'function') {
      try { this.bg = await host.loadImage(String(params.background)) } catch (_) { this.bg = null }
    }
    const points = []
    const lines = String(params.points ?? '').split(String.fromCharCode(10))
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      points.push(trimmed)
      if (points.length >= 4) break
    }
    this.points = points
  },
  dispose() {
    if (this.bg && typeof this.bg.close === 'function') this.bg.close()
    this.bg = null
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const S = Math.min(W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const center = String(p.align ?? 'left') === 'center'
    const duration = Math.max(0.2, Number(p.duration ?? 1.2))
    const dim = Math.max(0, Math.min(0.85, Number(p.dim ?? 0.5)))
    const chapter = String(p.chapter ?? '')
    const title = String(p.title ?? '')
    const subtitle = String(p.subtitle ?? '')
    const points = this.points ?? []
    const enter = easeOut(clamp(time / duration))
    if (this.bg) {
      const zoom = 1.06 - 0.06 * easeOut(clamp(time / 6))
      const fit = Math.max(W / this.bg.width, H / this.bg.height) * zoom
      const dw = this.bg.width * fit
      const dh = this.bg.height * fit
      ctx.save()
      ctx.drawImage(this.bg, (W - dw) / 2, (H - dh) / 2, dw, dh)
      ctx.fillStyle = 'rgba(3,7,18,' + dim + ')'
      ctx.fillRect(0, 0, W, H)
      const shade = ctx.createLinearGradient(0, 0, W, H)
      shade.addColorStop(0, 'rgba(3,7,18,0.55)')
      shade.addColorStop(0.55, 'rgba(3,7,18,0.12)')
      shade.addColorStop(1, 'rgba(3,7,18,0.65)')
      ctx.fillStyle = shade
      ctx.fillRect(0, 0, W, H)
      ctx.restore()
    }
    const margin = W * 0.09
    const maxW = W - margin * 2
    const eyebrowSize = Math.max(14, Math.round(S * 0.03))
    const subSize = Math.max(13, Math.round(S * 0.036))
    const pointSize = Math.max(12, Math.round(S * 0.031))
    let titleSize = Math.max(28, Math.round(S * 0.12))
    ctx.font = '900 ' + titleSize + 'px ' + family
    const titleLines = []
    const rawTitleLines = title.split(String.fromCharCode(10))
    for (const raw of rawTitleLines) {
      const t = raw.trim()
      if (t) titleLines.push(t)
    }
    if (titleLines.length === 0) titleLines.push('')
    while (titleSize > 18) {
      ctx.font = '900 ' + titleSize + 'px ' + family
      let widest = 0
      for (const line of titleLines) widest = Math.max(widest, ctx.measureText(line).width)
      if (widest <= maxW) break
      titleSize = Math.round(titleSize * 0.94)
    }
    const titleLineH = Math.round(titleSize * 1.16)
    const eyebrowH = eyebrowSize * 1.3
    const subH = subtitle ? subSize * 1.6 : 0
    const barH = Math.max(4, S * 0.006)
    const pointsH = points.length > 0 ? S * 0.035 + points.length * pointSize * 2.1 : 0
    const totalH = barH + S * 0.025 + eyebrowH + S * 0.012 + titleLineH * titleLines.length + S * 0.02 + subH + pointsH
    let y = (H - totalH) / 2
    const anchorX = center ? W / 2 : margin
    ctx.textAlign = center ? 'center' : 'left'
    ctx.textBaseline = 'middle'
    ctx.save()
    ctx.globalAlpha = easeOut(clamp(time / 0.35))
    const barW = (S * 0.1) * easeOut(clamp(time / 0.45))
    ctx.fillStyle = accent
    ctx.beginPath()
    ctx.roundRect(center ? anchorX - barW / 2 : anchorX, y, barW, barH, barH / 2)
    ctx.fill()
    y += barH + S * 0.025
    ctx.font = '700 ' + eyebrowSize + 'px ' + family
    ctx.fillStyle = accent
    ctx.fillText(chapter, anchorX, y + eyebrowH * 0.45)
    y += eyebrowH + S * 0.012
    ctx.save()
    ctx.globalAlpha = easeOut(clamp((time - 0.1) / 0.5))
    ctx.font = '900 ' + titleSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.shadowColor = 'rgba(0,0,0,0.45)'
    ctx.shadowBlur = S * 0.03
    ctx.shadowOffsetY = S * 0.01
    for (let i = 0; i < titleLines.length; i++) {
      const lp = easeOut(clamp((time - 0.08 - i * 0.08) / 0.5))
      ctx.save()
      ctx.globalAlpha = ctx.globalAlpha * lp
      ctx.fillText(titleLines[i], anchorX, y + titleLineH * i + titleLineH * 0.5 + (1 - lp) * S * 0.025)
      ctx.restore()
    }
    ctx.restore()
    y += titleLineH * titleLines.length + S * 0.02
    if (subtitle) {
      const sp = easeOut(clamp((time - 0.35) / 0.45))
      ctx.save()
      ctx.globalAlpha = sp
      ctx.font = '500 ' + subSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.82)'
      ctx.shadowColor = 'rgba(0,0,0,0.4)'
      ctx.shadowBlur = S * 0.02
      ctx.fillText(subtitle, anchorX, y + subH * 0.4)
      ctx.restore()
      y += subH
    }
    if (points.length > 0) {
      y += S * 0.035
      const dotR = Math.max(3, pointSize * 0.24)
      const rowH = pointSize * 2.1
      for (let i = 0; i < points.length; i++) {
        const pp = easeOut(clamp((time - 0.5 - i * 0.12) / 0.45))
        if (pp <= 0) continue
        ctx.save()
        ctx.globalAlpha = pp
        const baseY = y + i * rowH + (1 - pp) * S * 0.015
        let tx = anchorX
        if (center) {
          ctx.font = '500 ' + pointSize + 'px ' + family
          const tw = ctx.measureText(points[i]).width
          ctx.fillStyle = accent
          ctx.beginPath()
          ctx.arc(anchorX - tw / 2 - dotR * 2.2, baseY, dotR, 0, Math.PI * 2)
          ctx.fill()
          tx = anchorX
        } else {
          ctx.fillStyle = accent
          ctx.beginPath()
          ctx.arc(anchorX + dotR * 1.2, baseY, dotR, 0, Math.PI * 2)
          ctx.fill()
          tx = anchorX + dotR * 1.2 + pointSize * 1.1
        }
        ctx.font = '500 ' + pointSize + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.86)'
        ctx.shadowColor = 'rgba(0,0,0,0.35)'
        ctx.shadowBlur = S * 0.015
        ctx.fillText(points[i], tx, baseY)
        ctx.restore()
      }
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/chat-bubble":{manifest:wd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#6366f1')
    const prompt = String(p.prompt ?? '').trim()
    const answer = String(p.answer ?? '').trim()
    const userName = String(p.userName ?? '')
    const aiName = String(p.aiName ?? '')
    const duration = Math.max(1, Number(p.duration ?? 4.5))
    const useTyping = p.typing !== false
    const contentMaxW = W * 0.76
    const leftX = W / 2 - contentMaxW / 2
    const rightX = W / 2 + contentMaxW / 2
    const isWordChar = function (code) {
      return (code >= 48 && code <= 57) || (code >= 65 && code <= 90) || (code >= 97 && code <= 122) || code === 95 || code === 39 || code === 45
    }
    const tokenize = function (text) {
      const out = []
      let i = 0
      while (i < text.length) {
        const code = text.charCodeAt(i)
        if (text[i] === '\\n') { out.push({ text: '\\n', newline: true }); i += 1; continue }
        if (code === 32 || code === 9) { out.push({ text: ' ' }); i += 1; continue }
        if (isWordChar(code)) {
          let j = i + 1
          while (j < text.length && isWordChar(text.charCodeAt(j))) j += 1
          out.push({ text: text.slice(i, j) })
          i = j
          continue
        }
        out.push({ text: text[i] })
        i += 1
      }
      return out
    }
    let fontSize = Math.max(15, Math.round(H * 0.042))
    let layout = null
    for (let attempt = 0; attempt < 6; attempt++) {
      ctx.font = '500 ' + fontSize + 'px ' + family
      const maxTextW = contentMaxW * 0.82 - fontSize * 1.7
      const lineH = fontSize * 1.45
      const padX = fontSize * 0.85
      const padY = fontSize * 0.62
      const wrap = function (text) {
        const lines = []
        let cur = ''
        for (const tok of tokenize(text)) {
          if (tok.newline) { lines.push(cur); cur = ''; continue }
          const next = cur + tok.text
          if (cur && ctx.measureText(next).width > maxTextW) {
            lines.push(cur)
            cur = tok.text === ' ' ? '' : tok.text
          } else {
            cur = next
          }
        }
        if (cur || lines.length === 0) lines.push(cur)
        let width = 0
        for (const line of lines) width = Math.max(width, ctx.measureText(line).width)
        return { lines: lines, width: width + padX * 2, height: lines.length * lineH + padY * 2, lineH: lineH }
      }
      const user = wrap(prompt)
      const ai = wrap(answer)
      const labelH = fontSize * 1.25
      const gap = fontSize * 0.7
      const totalH = labelH + user.height + gap + labelH + ai.height
      layout = { user: user, ai: ai, labelH: labelH, gap: gap, totalH: totalH, fontSize: fontSize, padX: padX, padY: padY, lineH: lineH }
      if (totalH <= H * 0.78 || fontSize <= 12) break
      fontSize = Math.round(fontSize * 0.9)
    }
    const fs = layout.fontSize
    const top = Math.max(H * 0.1, (H - layout.totalH) / 2 - H * 0.02)
    const userProg = easeOut(clamp(time / 0.5))
    const thinkStart = 0.55
    const aiStart = 0.95
    const aiEnd = Math.max(aiStart + 0.6, duration - 0.5)
    if (userProg > 0) {
      ctx.save()
      ctx.globalAlpha = userProg
      ctx.translate((1 - userProg) * W * 0.05, 0)
      if (userName) {
        ctx.font = '600 ' + Math.round(fs * 0.82) + 'px ' + family
        ctx.fillStyle = accent
        ctx.textAlign = 'right'
        ctx.textBaseline = 'middle'
        ctx.fillText(userName, rightX - fs * 0.2, top + layout.labelH / 2)
      }
      const ux = rightX - layout.user.width
      const uy = top + layout.labelH
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(ux, uy, layout.user.width, layout.user.height, fs * 0.85)
      ctx.fill()
      ctx.save()
      ctx.beginPath()
      ctx.roundRect(ux, uy, layout.user.width, layout.user.height, fs * 0.85)
      ctx.clip()
      ctx.fillStyle = 'rgba(255,255,255,0.16)'
      ctx.fillRect(ux, uy, layout.user.width, layout.user.height * 0.48)
      ctx.restore()
      ctx.font = '500 ' + fs + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      for (let i = 0; i < layout.user.lines.length; i++) {
        ctx.fillText(layout.user.lines[i], ux + layout.padX, uy + layout.padY + layout.lineH * (i + 0.5))
      }
      ctx.restore()
    }
    const aiProg = easeOut(clamp((time - thinkStart) / 0.4))
    const aiTop = top + layout.labelH + layout.user.height + layout.gap
    if (aiProg > 0) {
      ctx.save()
      ctx.globalAlpha = aiProg
      ctx.translate(0, (1 - aiProg) * fs * 0.5)
      if (aiName) {
        ctx.font = '600 ' + Math.round(fs * 0.82) + 'px ' + family
        ctx.fillStyle = accent
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(aiName, leftX + fs * 0.2, aiTop + layout.labelH / 2)
      }
      const ax = leftX
      const ay = aiTop + layout.labelH
      const bw = Math.min(contentMaxW, Math.max(layout.ai.width, fs * 5))
      ctx.fillStyle = 'rgba(255,255,255,0.1)'
      ctx.beginPath()
      ctx.roundRect(ax, ay, bw, layout.ai.height, fs * 0.85)
      ctx.fill()
      ctx.lineWidth = Math.max(1, fs * 0.055)
      ctx.strokeStyle = 'rgba(255,255,255,0.2)'
      ctx.stroke()
      let totalChars = 0
      for (const line of layout.ai.lines) totalChars += Array.from(line).length
      const typingNow = useTyping && time >= aiStart && time < aiEnd
      let visible = 0
      if (time >= aiStart) {
        visible = useTyping ? Math.floor(clamp((time - aiStart) / Math.max(0.1, aiEnd - aiStart)) * totalChars) : totalChars
      }
      ctx.font = '500 ' + fs + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.94)'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      let consumed = 0
      for (let i = 0; i < layout.ai.lines.length; i++) {
        const line = layout.ai.lines[i]
        const chars = Array.from(line)
        const take = Math.max(0, Math.min(chars.length, visible - consumed))
        const shown = chars.slice(0, take).join('')
        const lineY = ay + layout.padY + layout.lineH * (i + 0.5)
        if (shown) ctx.fillText(shown, ax + layout.padX, lineY)
        consumed += chars.length
      }
      let cursorX = ax + layout.padX
      let cursorY = ay + layout.padY + layout.lineH * 0.5
      let cum = 0
      for (let i = 0; i < layout.ai.lines.length; i++) {
        const chars = Array.from(layout.ai.lines[i])
        const lineY = ay + layout.padY + layout.lineH * (i + 0.5)
        if (visible <= cum + chars.length) {
          const part = chars.slice(0, Math.max(0, visible - cum)).join('')
          cursorX = ax + layout.padX + ctx.measureText(part).width + fs * 0.08
          cursorY = lineY
          break
        }
        cum += chars.length
        cursorX = ax + layout.padX + ctx.measureText(layout.ai.lines[i]).width + fs * 0.08
        cursorY = lineY
      }
      if (typingNow && (visible < totalChars || (Math.floor(time * 2) % 2 === 0))) {
        ctx.fillStyle = accent
        ctx.fillRect(cursorX, cursorY - fs * 0.45, Math.max(2, fs * 0.08), fs * 0.9)
      }
      if (time >= thinkStart && time < aiStart) {
        const dots = Math.floor((time - thinkStart) / 0.12) % 3
        const dx = ax + layout.padX + fs * 0.5
        const dy = ay + layout.padY + layout.lineH * 0.5
        for (let d = 0; d < 3; d++) {
          ctx.beginPath()
          ctx.arc(dx + d * fs * 0.42, dy - (d === dots ? fs * 0.14 : 0), fs * 0.11, 0, Math.PI * 2)
          ctx.fillStyle = 'rgba(255,255,255,0.75)'
          ctx.fill()
        }
      }
      ctx.restore()
    }
  },
  dispose() {},
})
`},"builtin/checklist":{manifest:Ed,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#22c55e')
    const duration = Math.max(0.2, Number(p.duration ?? 1.4))
    const marker = String(p.marker ?? 'check')
    const items = []
    const lines = String(p.items ?? '').split('\\n')
    for (const line of lines) {
      const t = line.trim()
      if (!t) continue
      items.push(t)
      if (items.length >= 7) break
    }
    if (items.length === 0) return
    const title = String(p.title ?? '')
    const alphaIn = easeOut(clamp(time / 0.3))
    ctx.save()
    ctx.globalAlpha = alphaIn
    if (title) {
      const titleSize = Math.max(18, Math.round(H * 0.06))
      ctx.fillStyle = accent
      ctx.fillRect(W * 0.1, H * 0.135, Math.max(4, titleSize * 0.16), titleSize * 0.86)
      ctx.font = '800 ' + titleSize + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(title, W * 0.1 + titleSize * 0.45, H * 0.18)
    }
    const listTop = H * 0.26
    const listBottom = H * 0.88
    const n = items.length
    const slot = Math.min(H * 0.14, (listBottom - listTop) / n)
    const rowH = slot * 0.82
    const left = W * 0.1
    const listW = W * 0.8
    const circleR = rowH * 0.24
    const textSize0 = Math.max(13, Math.round(Math.min(H * 0.05, rowH * 0.42)))
    for (let i = 0; i < n; i++) {
      const delay = i * 0.12
      const prog = easeOut(clamp((time - delay) / 0.55))
      if (prog <= 0) continue
      const y = listTop + i * slot + (slot - rowH) / 2
      const cx = left + rowH * 0.32
      const cy = y + rowH / 2
      ctx.save()
      ctx.globalAlpha = alphaIn * prog
      ctx.translate(-(1 - prog) * W * 0.04, 0)
      ctx.fillStyle = 'rgba(255,255,255,0.06)'
      ctx.beginPath()
      ctx.roundRect(left, y, listW, rowH, rowH * 0.24)
      ctx.fill()
      ctx.lineWidth = Math.max(1, rowH * 0.015)
      ctx.strokeStyle = 'rgba(255,255,255,0.1)'
      ctx.stroke()
      ctx.fillStyle = indicatorColor(marker, accent, i)
      ctx.beginPath()
      ctx.arc(cx, cy, circleR, 0, Math.PI * 2)
      ctx.fill()
      if (marker === 'check') {
        const checkProg = clamp((time - delay - 0.15) / 0.35)
        ctx.save()
        ctx.strokeStyle = '#0b1220'
        ctx.lineWidth = Math.max(2, circleR * 0.22)
        ctx.lineCap = 'round'
        ctx.lineJoin = 'round'
        const x1 = cx - circleR * 0.42
        const y1 = cy + circleR * 0.02
        const x2 = cx - circleR * 0.08
        const y2 = cy + circleR * 0.34
        const x3 = cx + circleR * 0.46
        const y3 = cy - circleR * 0.34
        ctx.beginPath()
        ctx.moveTo(x1, y1)
        ctx.lineTo(x2, y2)
        if (checkProg > 0.35) {
          const t2 = (checkProg - 0.35) / 0.65
          ctx.lineTo(x2 + (x3 - x2) * t2, y2 + (y3 - y2) * t2)
        }
        ctx.stroke()
        ctx.restore()
      } else if (marker === 'number') {
        ctx.font = '800 ' + Math.round(circleR * 1.15) + 'px ' + family
        ctx.fillStyle = '#0b1220'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(String(i + 1), cx, cy)
      }
      const textX = left + rowH * 0.72
      const maxTextW = left + listW - rowH * 0.25 - textX
      let ts = textSize0
      ctx.font = '600 ' + ts + 'px ' + family
      while (ts > 11 && ctx.measureText(items[i]).width > maxTextW) {
        ts = Math.round(ts * 0.93)
        ctx.font = '600 ' + ts + 'px ' + family
      }
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(items[i], textX, cy)
      ctx.restore()
    }
    ctx.restore()
    function indicatorColor(m, color, index) {
      if (m === 'dot') return index % 2 === 0 ? color : 'rgba(255,255,255,0.85)'
      return color
    }
  },
  dispose() {},
})
`},"builtin/comment-card":{manifest:vf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.avatar = null
    if (params.avatar && typeof host.loadImage === 'function') {
      try { this.avatar = await host.loadImage(String(params.avatar)) } catch (_) { this.avatar = null }
    }
  },
  dispose() {
    if (this.avatar && typeof this.avatar.close === 'function') this.avatar.close()
    this.avatar = null
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const S = Math.min(W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const light = String(p.style ?? 'dark') === 'light'
    const duration = Math.max(0.2, Number(p.duration ?? 1))
    const cardW = Math.min(W * 0.88, H * 1.12)
    const pad = cardW * 0.045
    const name = String(p.name ?? '')
    const text = String(p.text ?? '')
    const meta = String(p.meta ?? '')
    const likes = String(p.likes ?? '')
    const reply = p.showReply === false ? '' : String(p.reply ?? '').trim()
    const showLikes = p.showLikes !== false
    const avatarSize = Math.max(34, Math.min(cardW * 0.115, S * 0.1))
    const textSize = Math.max(14, Math.round(Math.min(cardW * 0.052, S * 0.034)))
    const nameSize = Math.max(13, Math.round(textSize * 0.95))
    const metaSize = Math.max(10, Math.round(textSize * 0.76))
    const lineH = Math.round(textSize * 1.46)
    const textX = pad + avatarSize + pad * 0.7
    const innerW = cardW - pad * 2
    const textW = cardW - textX - pad
    ctx.font = '500 ' + textSize + 'px ' + family
    const textLines = wrapLines(ctx, text, textW, 5)
    const replySize = Math.max(12, Math.round(textSize * 0.88))
    const replyLineH = Math.round(replySize * 1.42)
    const replyPad = replySize * 0.85
    let replyLines = []
    if (reply) {
      ctx.font = '500 ' + replySize + 'px ' + family
      replyLines = wrapLines(ctx, reply, innerW - replyPad * 2 - replySize * 0.8, 3)
    }
    const headerH = avatarSize
    const textH = textLines.length * lineH
    const likeH = showLikes && likes ? Math.round(metaSize * 2.4) : 0
    const replyH = replyLines.length > 0 ? replyPad * 2 + replyLines.length * replyLineH + metaSize * 1.25 : 0
    const gap1 = S * 0.016
    const gap2 = S * 0.018
    const cardH = pad + headerH + gap1 + textH + gap2 + likeH + (replyLines.length > 0 ? gap2 + replyH : 0) + pad
    const cardX = (W - cardW) / 2
    const cardY = (H - cardH) / 2
    const enter = easeOut(clamp(time / duration))
    const alpha = easeOut(clamp(time / 0.35))
    ctx.save()
    ctx.globalAlpha = alpha
    ctx.translate(0, (1 - enter) * S * 0.055)
    ctx.shadowColor = light ? 'rgba(15,23,42,0.18)' : 'rgba(0,0,0,0.45)'
    ctx.shadowBlur = S * 0.04
    ctx.shadowOffsetY = S * 0.012
    ctx.fillStyle = light ? 'rgba(255,255,255,0.96)' : 'rgba(17,24,39,0.93)'
    ctx.beginPath()
    ctx.roundRect(cardX, cardY, cardW, cardH, S * 0.035)
    ctx.fill()
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.shadowOffsetY = 0
    ctx.lineWidth = Math.max(1, S * 0.0016)
    ctx.strokeStyle = light ? 'rgba(15,23,42,0.1)' : 'rgba(255,255,255,0.12)'
    ctx.stroke()
    const ax = cardX + pad
    const ay = cardY + pad
    ctx.save()
    ctx.beginPath()
    ctx.arc(ax + avatarSize / 2, ay + avatarSize / 2, avatarSize / 2, 0, Math.PI * 2)
    ctx.clip()
    const grad = ctx.createLinearGradient(ax, ay, ax + avatarSize, ay + avatarSize)
    grad.addColorStop(0, accent)
    grad.addColorStop(1, 'rgba(15,23,42,0.8)')
    ctx.fillStyle = grad
    ctx.fillRect(ax, ay, avatarSize, avatarSize)
    if (this.avatar) {
      const fit = Math.max(avatarSize / this.avatar.width, avatarSize / this.avatar.height)
      const dw = this.avatar.width * fit
      const dh = this.avatar.height * fit
      ctx.drawImage(this.avatar, ax + (avatarSize - dw) / 2, ay + (avatarSize - dh) / 2, dw, dh)
    } else {
      const initial = (name.replace('@', '') || 'U').trim().charAt(0) || 'U'
      ctx.font = '800 ' + Math.round(avatarSize * 0.46) + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(initial, ax + avatarSize / 2, ay + avatarSize / 2 + avatarSize * 0.02)
    }
    ctx.restore()
    const nx = ax + avatarSize + pad * 0.65
    ctx.font = '700 ' + nameSize + 'px ' + family
    ctx.fillStyle = light ? '#0f172a' : '#ffffff'
    ctx.textAlign = 'left'
    ctx.textBaseline = 'middle'
    ctx.fillText(name, nx, ay + avatarSize * 0.33)
    ctx.font = '500 ' + metaSize + 'px ' + family
    ctx.fillStyle = light ? 'rgba(15,23,42,0.55)' : 'rgba(255,255,255,0.55)'
    ctx.fillText(meta, nx, ay + avatarSize * 0.72)
    if (showLikes && likes) {
      const lx = cardX + cardW - pad
      const ly = ay + avatarSize * 0.36
      ctx.font = '600 ' + Math.round(metaSize * 1.05) + 'px ' + family
      ctx.textAlign = 'right'
      ctx.fillStyle = light ? 'rgba(15,23,42,0.62)' : 'rgba(255,255,255,0.72)'
      ctx.fillText(likes, lx, ly)
      const likesW = ctx.measureText(likes).width
      const hx = lx - likesW - metaSize * 0.72
      const beat = 1 + 0.14 * Math.sin(Math.PI * clamp((time - 0.75) / 0.4))
      ctx.save()
      ctx.translate(hx, ly)
      ctx.scale(beat, beat)
      ctx.fillStyle = accent
      const hs = metaSize * 0.62
      ctx.beginPath()
      ctx.moveTo(0, hs * 0.9)
      ctx.bezierCurveTo(-hs * 1.45, -hs * 0.05, -hs * 0.68, -hs * 1.2, 0, -hs * 0.42)
      ctx.bezierCurveTo(hs * 0.68, -hs * 1.2, hs * 1.45, -hs * 0.05, 0, hs * 0.9)
      ctx.fill()
      ctx.restore()
    }
    let y = ay + headerH + gap1
    ctx.font = '500 ' + textSize + 'px ' + family
    ctx.fillStyle = light ? '#0f172a' : '#ffffff'
    ctx.textAlign = 'left'
    ctx.textBaseline = 'middle'
    const textAlpha = easeOut(clamp((time - 0.12) / 0.45))
    ctx.globalAlpha = alpha * textAlpha
    for (let i = 0; i < textLines.length; i++) {
      ctx.fillText(textLines[i], ax + textX, y + lineH * i + lineH * 0.5)
    }
    y += textH
    ctx.globalAlpha = alpha
    if (showLikes && likes) {
      y += gap2
      const rowY = y + likeH * 0.5
      ctx.font = '500 ' + Math.round(metaSize * 0.95) + 'px ' + family
      ctx.fillStyle = light ? 'rgba(15,23,42,0.45)' : 'rgba(255,255,255,0.45)'
      ctx.textAlign = 'left'
      ctx.fillText('♡  ' + likes + ' 人赞过', ax, rowY)
      ctx.fillStyle = light ? 'rgba(15,23,42,0.35)' : 'rgba(255,255,255,0.35)'
      ctx.textAlign = 'right'
      ctx.fillText('回复', ax + innerW, rowY)
      ctx.textAlign = 'left'
      y += likeH
    }
    if (replyLines.length > 0) {
      y += gap2
      const rx = ax
      const rw = innerW
      const rh = replyH
      ctx.fillStyle = hexA(accent, light ? 0.1 : 0.14)
      ctx.beginPath()
      ctx.roundRect(rx, y, rw, rh, S * 0.02)
      ctx.fill()
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(rx, y + replyPad * 0.6, Math.max(3, S * 0.0035), rh - replyPad * 1.2, S * 0.002)
      ctx.fill()
      ctx.font = '700 ' + Math.round(metaSize * 0.98) + 'px ' + family
      ctx.fillStyle = accent
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText('作者回复', rx + replyPad, y + replyPad * 0.7)
      const rAlpha = easeOut(clamp((time - 0.45) / 0.45))
      ctx.save()
      ctx.globalAlpha = alpha * rAlpha
      ctx.font = '500 ' + replySize + 'px ' + family
      ctx.fillStyle = light ? 'rgba(15,23,42,0.82)' : 'rgba(255,255,255,0.88)'
      const ry = y + replyPad * 1.35 + metaSize * 0.9
      for (let i = 0; i < replyLines.length; i++) {
        ctx.fillText(replyLines[i], rx + replyPad + replySize * 0.25, ry + i * replyLineH + replyLineH * 0.3)
      }
      ctx.restore()
    }
    ctx.restore()
    function wrapLines(c, raw, maxW, maxLines) {
      const out = []
      const paragraphs = String(raw ?? '').split(String.fromCharCode(10))
      for (let pi = 0; pi < paragraphs.length; pi++) {
        const para = paragraphs[pi].trim()
        if (!para) continue
        let line = ''
        for (let i = 0; i < para.length; i++) {
          const ch = para[i]
          const test = line + ch
          if (c.measureText(test).width > maxW && line) {
            out.push(line)
            line = ch
            if (out.length >= maxLines) break
          } else {
            line = test
          }
        }
        if (out.length >= maxLines) break
        if (line) out.push(line)
        if (out.length >= maxLines) break
      }
      if (out.length === maxLines) {
        const joined = out.join('')
        const totalLen = stripWs(String(raw ?? '')).length
        if (stripWs(joined).length < totalLen) {
          let last = out[out.length - 1]
          while (last.length > 1 && c.measureText(last + '…').width > maxW) last = last.slice(0, -1)
          out[out.length - 1] = last + '…'
        }
      }
      return out
    }
    function stripWs(str) {
      let o = ''
      for (let i = 0; i < str.length; i++) {
        if (str.charCodeAt(i) > 32) o += str.charAt(i)
      }
      return o
    }
    function hexA(hex, a) {
      const s = String(hex || '#38bdf8').replace('#', '')
      const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
      const n = parseInt(full, 16)
      if (!isFinite(n) || full.length !== 6) return 'rgba(56,189,248,' + a + ')'
      return 'rgba(' + ((n >> 16) & 255) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + a + ')'
    }
  },
  dispose() {},
})
`},"builtin/compare-vs":{manifest:Sf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    const load = async function (ref) {
      if (!ref || typeof host.loadImage !== 'function') return null
      try { return await host.loadImage(String(ref)) } catch (_) { return null }
    }
    this.leftImg = await load(params.leftImage)
    this.rightImg = await load(params.rightImage)
    const rows = []
    const lines = String(params.features ?? '').split(String.fromCharCode(10))
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const parts = trimmed.split('|')
      rows.push({ label: (parts[0] ?? '').trim(), left: (parts[1] ?? '').trim(), right: (parts[2] ?? '').trim() })
      if (rows.length >= 7) break
    }
    this.rows = rows
  },
  dispose() {
    if (this.leftImg && typeof this.leftImg.close === 'function') this.leftImg.close()
    if (this.rightImg && typeof this.rightImg.close === 'function') this.rightImg.close()
    this.leftImg = null
    this.rightImg = null
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    ctx.clearRect(0, 0, W, H)
    const S = Math.min(W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const duration = Math.max(0.2, Number(p.duration ?? 1.5))
    const winner = String(p.winner ?? 'right')
    const title = String(p.title ?? '').trim()
    const leftName = String(p.leftName ?? 'A')
    const rightName = String(p.rightName ?? 'B')
    const rows = this.rows || []
    const aIn = easeOut(clamp(time / 0.35))
    ctx.save()
    ctx.globalAlpha = aIn
    const marginX = W * 0.08
    let top = H * 0.08
    if (title) {
      const ts = Math.max(20, Math.round(Math.min(S * 0.056, W * 0.06)))
      ctx.font = '800 ' + ts + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.shadowColor = 'rgba(0,0,0,0.4)'
      ctx.shadowBlur = S * 0.02
      ctx.fillText(title, marginX, top + ts * 0.6)
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
      ctx.fillStyle = accent
      const uw = S * 0.085 * easeOut(clamp(time / 0.5))
      ctx.beginPath()
      ctx.roundRect(marginX, top + ts * 1.3, uw, Math.max(3, S * 0.006), S * 0.003)
      ctx.fill()
      top += ts * 1.85
    }
    const bottom = H * 0.9
    const gap = S * 0.05
    const areaW = W - marginX * 2
    const paneW = (areaW - gap) / 2
    const nRows = rows.length
    let rowH = Math.max(26, Math.min(S * 0.075, (bottom - top) * 0.42 / Math.max(1, nRows) / 0.86))
    if (nRows === 0) rowH = 0
    const rowsTotal = rowH * nRows + (nRows > 0 ? S * 0.025 : 0)
    const imgTop = top
    const imgH = Math.max(S * 0.22, bottom - top - rowsTotal)
    const radius = S * 0.035
    const leftX = marginX
    const rightX = marginX + paneW + gap
    const leftIn = easeOut(clamp(time / 0.55))
    const rightIn = easeOut(clamp((time - 0.12) / 0.55))
    drawPane.call(this, leftX, imgTop, paneW, imgH, this.leftImg, leftName, winner === 'left', leftIn, -1)
    drawPane.call(this, rightX, imgTop, paneW, imgH, this.rightImg, rightName, winner === 'right', rightIn, 1)
    if (p.showVS !== false) {
      const vsPop = back(clamp((time - 0.3) / 0.5))
      if (vsPop > 0) {
        const cx = W / 2
        const cy = imgTop + imgH * 0.5
        const r = Math.max(22, S * 0.062) * vsPop
        const pulse = 1 + 0.035 * Math.sin(time * 3.2)
        ctx.save()
        ctx.translate(cx, cy)
        ctx.scale(pulse, pulse)
        ctx.shadowColor = hexA(accent, 0.55)
        ctx.shadowBlur = S * 0.05
        ctx.fillStyle = '#0b1220'
        ctx.beginPath()
        ctx.arc(0, 0, r, 0, Math.PI * 2)
        ctx.fill()
        ctx.shadowColor = 'transparent'
        ctx.shadowBlur = 0
        ctx.lineWidth = Math.max(2, r * 0.09)
        ctx.strokeStyle = accent
        ctx.stroke()
        ctx.fillStyle = '#ffffff'
        ctx.font = '900 ' + Math.round(r * 0.72) + 'px ' + family
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText('VS', 0, r * 0.04)
        ctx.restore()
      }
    }
    const rowsTop = imgTop + imgH + S * 0.025
    for (let i = 0; i < nRows; i++) {
      const row = rows[i]
      const prog = easeOut(clamp((time - 0.4 - i * 0.09) / 0.45))
      if (prog <= 0) continue
      const ry = rowsTop + i * rowH
      const rh = rowH * 0.84
      const y = ry + (rowH - rh) / 2
      ctx.save()
      ctx.globalAlpha = aIn * prog
      ctx.translate(0, (1 - prog) * S * 0.02)
      ctx.fillStyle = 'rgba(255,255,255,0.07)'
      ctx.beginPath()
      ctx.roundRect(marginX, y, areaW, rh, rh * 0.22)
      ctx.fill()
      ctx.lineWidth = Math.max(1, S * 0.0012)
      ctx.strokeStyle = 'rgba(255,255,255,0.1)'
      ctx.stroke()
      const labelW = areaW * 0.26
      const cellW = (areaW - labelW) / 2
      let fs = Math.max(11, Math.round(Math.min(S * 0.031, rh * 0.42)))
      ctx.font = '600 ' + fs + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.62)'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      while (fs > 9 && ctx.measureText(row.label).width > labelW - S * 0.03) {
        fs -= 1
        ctx.font = '600 ' + fs + 'px ' + family
      }
      ctx.fillText(row.label, marginX + areaW * 0.035, y + rh / 2)
      drawVal(ctx, row.left, marginX + labelW + cellW / 2, y + rh / 2, cellW - S * 0.02, rh, S, winner === 'left')
      drawVal(ctx, row.right, marginX + labelW + cellW * 1.5, y + rh / 2, cellW - S * 0.02, rh, S, winner === 'right')
      ctx.restore()
    }
    ctx.restore()
    function drawPane(px, py, pw, ph, img, name, isWinner, prog, dir) {
      if (prog <= 0) return
      ctx.save()
      ctx.globalAlpha = aIn * prog
      ctx.translate(dir * (1 - prog) * S * 0.06, 0)
      ctx.save()
      ctx.beginPath()
      ctx.roundRect(px, py, pw, ph, radius)
      ctx.clip()
      const grad = ctx.createLinearGradient(px, py, px + pw, py + ph)
      grad.addColorStop(0, 'rgba(30,41,59,0.95)')
      grad.addColorStop(1, 'rgba(15,23,42,0.95)')
      ctx.fillStyle = grad
      ctx.fillRect(px, py, pw, ph)
      if (img) {
        const fit = Math.max(pw / img.width, ph / img.height)
        const dw = img.width * fit
        const dh = img.height * fit
        ctx.drawImage(img, px + (pw - dw) / 2, py + (ph - dh) / 2, dw, dh)
      } else {
        ctx.fillStyle = 'rgba(255,255,255,0.08)'
        ctx.font = '900 ' + Math.round(Math.min(pw, ph) * 0.34) + 'px ' + family
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText((name || '?').trim().charAt(0) || '?', px + pw / 2, py + ph / 2)
      }
      const shade = ctx.createLinearGradient(0, py + ph * 0.45, 0, py + ph)
      shade.addColorStop(0, 'rgba(3,7,18,0)')
      shade.addColorStop(1, 'rgba(3,7,18,0.82)')
      ctx.fillStyle = shade
      ctx.fillRect(px, py + ph * 0.45, pw, ph * 0.55)
      ctx.restore()
      ctx.lineWidth = isWinner ? Math.max(2.5, S * 0.005) : Math.max(1, S * 0.0016)
      ctx.strokeStyle = isWinner ? accent : 'rgba(255,255,255,0.16)'
      if (isWinner) {
        ctx.shadowColor = hexA(accent, 0.55)
        ctx.shadowBlur = S * 0.035
      }
      ctx.beginPath()
      ctx.roundRect(px, py, pw, ph, radius)
      ctx.stroke()
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
      const nameSize = Math.max(14, Math.round(Math.min(pw * 0.095, ph * 0.14, S * 0.038)))
      let ns = nameSize
      ctx.font = '800 ' + ns + 'px ' + family
      while (ns > 11 && ctx.measureText(name).width > pw - S * 0.04) {
        ns -= 1
        ctx.font = '800 ' + ns + 'px ' + family
      }
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(name, px + S * 0.025, py + ph - Math.max(16, S * 0.032))
      if (isWinner) {
        const badgePop = back(clamp((time - 0.65) / 0.45))
        if (badgePop > 0) {
          const bs = Math.max(10, Math.round(S * 0.024))
          ctx.font = '800 ' + bs + 'px ' + family
          const label = '推荐'
          const bw = ctx.measureText(label).width + bs * 2.4
          const bh = bs * 1.85
          const bx = px + pw - bw - S * 0.02
          const by = py + S * 0.02
          ctx.save()
          ctx.translate(bx + bw / 2, by + bh / 2)
          ctx.scale(badgePop, badgePop)
          ctx.fillStyle = accent
          ctx.beginPath()
          ctx.roundRect(-bw / 2, -bh / 2, bw, bh, bh / 2)
          ctx.fill()
          ctx.fillStyle = '#071018'
          ctx.textAlign = 'center'
          ctx.textBaseline = 'middle'
          ctx.fillText(label, 0, bs * 0.04)
          ctx.restore()
        }
      }
      ctx.restore()
    }
    function drawVal(c, raw, centerX, centerY, maxW, rh, S2, isWinner) {
      let fs = Math.max(11, Math.round(Math.min(S2 * 0.031, rh * 0.42)))
      c.font = (isWinner ? '800 ' : '500 ') + fs + 'px ' + family
      while (fs > 9 && c.measureText(raw).width > maxW) {
        fs -= 1
        c.font = (isWinner ? '800 ' : '500 ') + fs + 'px ' + family
      }
      if (isWinner) {
        const r = fs * 0.34
        const tw = c.measureText(raw).width
        const total = tw + r * 2.9
        const startX = centerX - total / 2
        c.fillStyle = accent
        c.beginPath()
        c.arc(startX + r, centerY, r, 0, Math.PI * 2)
        c.fill()
        c.strokeStyle = '#071018'
        c.lineWidth = Math.max(1.5, r * 0.32)
        c.lineCap = 'round'
        c.lineJoin = 'round'
        c.beginPath()
        c.moveTo(startX + r * 0.55, centerY)
        c.lineTo(startX + r * 0.9, centerY + r * 0.36)
        c.lineTo(startX + r * 1.5, centerY - r * 0.34)
        c.stroke()
        c.fillStyle = accent
        c.textAlign = 'left'
        c.textBaseline = 'middle'
        c.fillText(raw, startX + r * 2.9, centerY)
      } else {
        c.fillStyle = '#ffffff'
        c.textAlign = 'center'
        c.textBaseline = 'middle'
        c.fillText(raw, centerX, centerY)
      }
    }
    function hexA(hex, a) {
      const s = String(hex || '#38bdf8').replace('#', '')
      const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
      const n = parseInt(full, 16)
      if (!isFinite(n) || full.length !== 6) return 'rgba(56,189,248,' + a + ')'
      return 'rgba(' + ((n >> 16) & 255) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + a + ')'
    }
  },
  dispose() {},
})
`},"builtin/confetti-burst":{manifest:yd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.particles = []
    const count = Math.max(10, Math.min(160, Math.round(Number(params.count ?? 60))))
    const hash = function (n) {
      let x = Math.imul((n + 1) >>> 0, 2654435761) >>> 0
      x ^= x >>> 16
      x = Math.imul(x, 2246822519) >>> 0
      x ^= x >>> 13
      x = Math.imul(x, 3266489917) >>> 0
      x ^= x >>> 16
      return (x >>> 0) / 4294967296
    }
    for (let i = 0; i < count; i++) {
      const base = i * 7
      const angle = -Math.PI / 2 + (hash(base) - 0.5) * Math.PI * 1.6
      const speed = 0.18 + hash(base + 1) * 0.42
      this.particles.push({
        vx: Math.cos(angle) * speed,
        vy: Math.sin(angle) * speed,
        size: 0.6 + hash(base + 2) * 0.9,
        spin: (hash(base + 3) - 0.5) * 10,
        rot: hash(base + 4) * Math.PI * 2,
        color: Math.floor(hash(base + 5) * 7),
        round: hash(base + 6) > 0.65,
        delay: hash(base + 2) * 0.12,
      })
    }
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#f59e0b')
    const palette = [accent, '#fde047', '#fb7185', '#38bdf8', '#a78bfa', '#34d399', '#ffffff']
    const title = String(p.title ?? '')
    const cx = W / 2
    const cy = H * 0.45
    const pop = clamp(time / 0.5)
    if (title) {
      const titleSize = Math.max(24, Math.round(H * 0.12))
      ctx.save()
      ctx.translate(cx, cy)
      const s = 0.6 + 0.4 * back(pop)
      ctx.scale(s, s)
      ctx.globalAlpha = easeOut(clamp(time / 0.25))
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.font = '700 ' + titleSize + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.shadowColor = accent
      ctx.shadowBlur = titleSize * 0.35
      ctx.fillText(title, 0, 0)
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
      ctx.restore()
    }
    const life = 2.6
    if (time > life + 0.2) return
    const fade = 1 - clamp((time - 1.9) / 0.8)
    if (fade <= 0) return
    const unit = Math.min(W, H)
    const g = unit * 0.55
    ctx.save()
    ctx.globalAlpha = fade
    for (const part of this.particles) {
      const t = time - part.delay
      if (t <= 0) continue
      const ox = cx
      const oy = cy + H * 0.02
      const x = ox + part.vx * unit * t
      const y = oy + part.vy * unit * t + 0.5 * g * t * t
      if (y > H * 1.15 || x < -W * 0.2 || x > W * 1.2) continue
      const size = Math.max(4, unit * 0.016 * part.size)
      ctx.save()
      ctx.translate(x, y)
      ctx.rotate(part.rot + part.spin * t)
      ctx.fillStyle = palette[part.color % palette.length]
      if (part.round) {
        ctx.beginPath()
        ctx.arc(0, 0, size * 0.5, 0, Math.PI * 2)
        ctx.fill()
      } else {
        ctx.fillRect(-size * 0.5, -size * 0.28, size, size * 0.56)
      }
      ctx.restore()
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/count-up":{manifest:hd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#f59e0b')
    const duration = Math.max(0.1, Number(p.duration ?? 1.4))
    const decimals = Math.max(0, Math.min(2, Math.round(Number(p.decimals ?? 0))))
    const target = Number(p.value ?? 0)
    const progress = 1 - Math.pow(1 - clamp(time / duration), 4)
    const current = target * progress
    const fmt = function (n) {
      const fixed = Math.abs(n).toFixed(decimals)
      const parts = fixed.split('.')
      let s = parts[0]
      let out = ''
      for (let i = 0; i < s.length; i++) {
        if (i > 0 && (s.length - i) % 3 === 0) out += ','
        out += s[i]
      }
      return (n < 0 ? '-' : '') + out + (parts[1] ? '.' + parts[1] : '')
    }
    const intro = easeOut(clamp(time / 0.35))
    const label = String(p.label ?? '')
    const prefix = String(p.prefix ?? '')
    const suffix = String(p.suffix ?? '')
    const numberText = fmt(current)
    const cy = H * 0.5
    const labelSize = Math.max(14, Math.round(H * 0.052))
    let numberSize = Math.max(28, Math.round(H * 0.19))
    const sideSize = Math.max(16, Math.round(numberSize * 0.42))
    ctx.save()
    ctx.translate(W / 2, cy)
    const scale = 0.92 + 0.08 * intro
    ctx.scale(scale, scale)
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.globalAlpha = intro
    if (label) {
      ctx.font = '600 ' + labelSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.78)'
      ctx.fillText(label, 0, -H * 0.19)
    }
    ctx.fillStyle = accent
    const lineW = Math.min(W * 0.16, labelSize * 4) * intro
    const lineH = Math.max(3, Math.round(H * 0.006))
    ctx.globalAlpha = intro
    ctx.beginPath()
    ctx.roundRect(-lineW / 2, -H * 0.135, lineW, lineH, lineH / 2)
    ctx.fill()
    ctx.font = '700 ' + numberSize + 'px ' + family
    let valueW = ctx.measureText(numberText).width
    ctx.font = '700 ' + sideSize + 'px ' + family
    const prefixW = prefix ? ctx.measureText(prefix).width + sideSize * 0.12 : 0
    const suffixW = suffix ? ctx.measureText(suffix).width + sideSize * 0.12 : 0
    const totalW = prefixW + valueW + suffixW
    const maxW = W * 0.86
    if (totalW > maxW) {
      numberSize = Math.max(20, Math.round(numberSize * maxW / totalW))
      ctx.font = '700 ' + numberSize + 'px ' + family
      valueW = ctx.measureText(numberText).width
    }
    let x = -totalW / 2
    ctx.textAlign = 'left'
    ctx.textBaseline = 'middle'
    if (prefix) {
      ctx.font = '600 ' + sideSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.82)'
      ctx.fillText(prefix, x, numberSize * 0.06)
      x += prefixW
    }
    ctx.font = '700 ' + numberSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.shadowColor = accent
    ctx.shadowBlur = numberSize * 0.22
    ctx.fillText(numberText, x, 0)
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    x += valueW
    if (suffix) {
      ctx.font = '600 ' + sideSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.82)'
      ctx.fillText(suffix, x, numberSize * 0.06)
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/countdown-ring":{manifest:vd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#ef4444')
    const total = Math.max(0.1, Number(p.seconds ?? 10))
    const unit = String(p.unit ?? '秒')
    const label = String(p.label ?? '')
    const progress = clamp(time / total)
    const remaining = Math.max(0, total - time)
    const shown = remaining > 0.001 ? Math.ceil(remaining) : 0
    const cx = W / 2
    const cy = H * 0.45
    const R = Math.min(W, H) * 0.17
    const lw = R * 0.16
    const intro = easeOut(clamp(time / 0.4))
    const urgent = remaining <= 3 && remaining > 0 ? 0.03 * Math.sin(time * 12) : 0
    ctx.save()
    ctx.translate(cx, cy)
    ctx.scale(1 + urgent, 1 + urgent)
    ctx.globalAlpha = intro
    ctx.lineWidth = lw
    ctx.lineCap = 'round'
    ctx.strokeStyle = 'rgba(255,255,255,0.16)'
    ctx.beginPath()
    ctx.arc(0, 0, R, 0, Math.PI * 2)
    ctx.stroke()
    const remainFrac = 1 - progress
    if (remainFrac > 0.001) {
      ctx.strokeStyle = accent
      ctx.shadowColor = accent
      ctx.shadowBlur = R * 0.18
      ctx.beginPath()
      ctx.arc(0, 0, R, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * remainFrac)
      ctx.stroke()
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
    }
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    const numSize = Math.max(24, Math.round(R * 0.86))
    ctx.font = '700 ' + numSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.fillText(String(shown), 0, -R * 0.04)
    if (unit) {
      const unitSize = Math.max(12, Math.round(R * 0.22))
      ctx.font = '600 ' + unitSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.72)'
      ctx.fillText(unit, 0, R * 0.42)
    }
    ctx.restore()
    if (label) {
      ctx.save()
      ctx.globalAlpha = intro
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      const labelSize = Math.max(14, Math.round(H * 0.048))
      ctx.font = '600 ' + labelSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.85)'
      ctx.fillText(label, cx, cy + R + lw * 0.5 + labelSize * 1.2)
      ctx.restore()
    }
  },
  dispose() {},
})
`},"builtin/cta-endcard":{manifest:_f,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.avatar = null
    if (params.avatar && typeof host.loadImage === 'function') {
      try { this.avatar = await host.loadImage(String(params.avatar)) } catch (_) { this.avatar = null }
    }
    const counts = []
    const lines = String(params.counts ?? '').split(String.fromCharCode(10))
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const parts = trimmed.split('|')
      counts.push({ label: parts.length > 1 ? parts[0].trim() : '', value: parts.length > 1 ? parts.slice(1).join('|').trim() : trimmed })
      if (counts.length >= 3) break
    }
    this.counts = counts
  },
  dispose() {
    if (this.avatar && typeof this.avatar.close === 'function') this.avatar.close()
    this.avatar = null
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    ctx.clearRect(0, 0, W, H)
    const S = Math.min(W, H)
    const accent = String(p.accent ?? '#fe2c55')
    const duration = Math.max(0.2, Number(p.duration ?? 1.2))
    const name = String(p.name ?? '')
    const handle = String(p.handle ?? '')
    const headline = String(p.headline ?? '')
    const cta = String(p.cta ?? '关注')
    const counts = this.counts ?? []
    const inAlpha = easeOut(clamp(time / 0.4))
    const r = S * 0.088
    const nameSize = Math.max(16, Math.round(S * 0.044))
    const handleSize = Math.max(11, Math.round(S * 0.027))
    const countSize = Math.max(11, Math.round(S * 0.026))
    const btnH = Math.max(30, Math.round(S * 0.085))
    const btnFont = Math.max(14, Math.round(S * 0.036))
    let headSize = Math.max(20, Math.round(S * 0.06))
    ctx.font = '800 ' + headSize + 'px ' + family
    const maxHeadW = Math.min(W * 0.76, H * 1.1)
    while (headSize > 15 && ctx.measureText(headline).width > maxHeadW) {
      headSize = Math.round(headSize * 0.94)
      ctx.font = '800 ' + headSize + 'px ' + family
    }
    ctx.font = '700 ' + btnFont + 'px ' + family
    const btnW = Math.max(S * 0.3, ctx.measureText(cta).width + btnH * 1.5)
    const countsH = counts.length > 0 ? countSize * 1.8 : 0
    const blockH = r * 2 + S * 0.025 + nameSize * 1.25 + handleSize * 1.5 + S * 0.035 + headSize * 1.2 + S * 0.04 + btnH + (counts.length > 0 ? S * 0.04 + countsH : 0)
    const cardW = Math.min(W * 0.86, H * 1.12)
    const padY = S * 0.075
    const cardH = blockH + padY * 2
    const cardX = (W - cardW) / 2
    const cardY = (H - cardH) / 2
    const pop = back(clamp(time / 0.5))
    ctx.save()
    ctx.globalAlpha = inAlpha
    if (p.showBackdrop !== false) {
      ctx.save()
      ctx.translate(W / 2, H / 2)
      ctx.scale(0.96 + 0.04 * pop, 0.96 + 0.04 * pop)
      ctx.translate(-W / 2, -H / 2)
      const bg = ctx.createLinearGradient(0, cardY, 0, cardY + cardH)
      bg.addColorStop(0, 'rgba(15,22,38,0.94)')
      bg.addColorStop(1, 'rgba(8,12,24,0.96)')
      ctx.fillStyle = bg
      ctx.shadowColor = 'rgba(0,0,0,0.45)'
      ctx.shadowBlur = S * 0.05
      ctx.shadowOffsetY = S * 0.015
      ctx.beginPath()
      ctx.roundRect(cardX, cardY, cardW, cardH, S * 0.05)
      ctx.fill()
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
      ctx.shadowOffsetY = 0
      ctx.lineWidth = Math.max(1, S * 0.002)
      ctx.strokeStyle = 'rgba(255,255,255,0.14)'
      ctx.stroke()
      const glow = ctx.createRadialGradient(W / 2, cardY + padY + r, 0, W / 2, cardY + padY + r, r * 3.4)
      glow.addColorStop(0, hexA(accent, 0.28))
      glow.addColorStop(1, hexA(accent, 0))
      ctx.fillStyle = glow
      ctx.fillRect(cardX, cardY, cardW, Math.min(cardH, r * 7))
      ctx.restore()
    }
    let y = cardY + padY
    const cx = W / 2
    const avatarCy = y + r
    ctx.save()
    ctx.beginPath()
    ctx.arc(cx, avatarCy, r, 0, Math.PI * 2)
    ctx.closePath()
    ctx.clip()
    const grad = ctx.createLinearGradient(cx - r, avatarCy - r, cx + r, avatarCy + r)
    grad.addColorStop(0, accent)
    grad.addColorStop(1, 'rgba(15,23,42,0.9)')
    ctx.fillStyle = grad
    ctx.fillRect(cx - r, avatarCy - r, r * 2, r * 2)
    if (this.avatar) {
      const fit = Math.max((r * 2) / this.avatar.width, (r * 2) / this.avatar.height)
      const dw = this.avatar.width * fit
      const dh = this.avatar.height * fit
      ctx.drawImage(this.avatar, cx - dw / 2, avatarCy - dh / 2, dw, dh)
    } else {
      const initial = (name || 'V').trim().charAt(0) || 'V'
      ctx.font = '800 ' + Math.round(r * 0.95) + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(initial, cx, avatarCy + r * 0.04)
    }
    ctx.restore()
    ctx.lineWidth = Math.max(2, S * 0.006)
    ctx.strokeStyle = accent
    ctx.beginPath()
    ctx.arc(cx, avatarCy, r + S * 0.008, 0, Math.PI * 2)
    ctx.stroke()
    y += r * 2 + S * 0.025
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.font = '800 ' + nameSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.fillText(name, cx, y + nameSize * 0.62)
    y += nameSize * 1.25
    ctx.font = '600 ' + handleSize + 'px ' + family
    ctx.fillStyle = 'rgba(255,255,255,0.62)'
    ctx.fillText(handle, cx, y + handleSize * 0.62)
    y += handleSize * 1.5 + S * 0.035
    ctx.font = '800 ' + headSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.fillText(headline, cx, y + headSize * 0.62)
    y += headSize * 1.2 + S * 0.04
    const press = clamp((time - 0.85) / 0.26)
    const pressed = press >= 1
    const pressScale = 1 - 0.07 * Math.sin(Math.PI * press)
    const btnPop = back(clamp((time - 0.28) / 0.45))
    const btnCx = cx
    const btnCy = y + btnH / 2
    const label = pressed ? '已关注' : cta
    ctx.save()
    ctx.translate(btnCx, btnCy)
    ctx.scale(pressScale * btnPop, pressScale * btnPop)
    if (pressed) {
      const ring = clamp((time - 1.08) / 0.55)
      if (ring < 1) {
        ctx.strokeStyle = hexA(accent, (1 - ring) * 0.55)
        ctx.lineWidth = Math.max(2, S * 0.006)
        ctx.beginPath()
        ctx.roundRect(-btnW / 2 - ring * btnH * 0.6, -btnH / 2 - ring * btnH * 0.45, btnW + ring * btnH * 1.2, btnH + ring * btnH * 0.9, btnH * 0.5)
        ctx.stroke()
      }
    }
    ctx.fillStyle = accent
    ctx.beginPath()
    ctx.roundRect(-btnW / 2, -btnH / 2, btnW, btnH, btnH / 2)
    ctx.fill()
    ctx.font = '800 ' + btnFont + 'px ' + family
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    const iconSize = btnFont * 0.62
    const labelW = ctx.measureText(label).width
    const contentW = iconSize * 1.5 + labelW
    const startX = -contentW / 2
    ctx.fillStyle = '#ffffff'
    ctx.fillText(label, startX + iconSize * 1.5, btnFont * 0.04)
    ctx.strokeStyle = '#ffffff'
    ctx.lineWidth = Math.max(2, iconSize * 0.24)
    ctx.lineCap = 'round'
    ctx.lineJoin = 'round'
    ctx.beginPath()
    if (!pressed) {
      ctx.moveTo(startX + iconSize * 0.5, 0)
      ctx.lineTo(startX + iconSize * 1.35, 0)
      ctx.moveTo(startX + iconSize * 0.925, -iconSize * 0.42)
      ctx.lineTo(startX + iconSize * 1.35, 0)
      ctx.lineTo(startX + iconSize * 0.925, iconSize * 0.42)
    } else {
      ctx.moveTo(startX, 0)
      ctx.lineTo(startX + iconSize * 0.38, iconSize * 0.36)
      ctx.lineTo(startX + iconSize * 1.1, -iconSize * 0.36)
    }
    ctx.stroke()
    ctx.restore()
    y += btnH
    if (counts.length > 0) {
      y += S * 0.04
      const slotW = Math.min(cardW * 0.8, S * 1.15) / counts.length
      const startX = cx - (slotW * counts.length) / 2
      for (let i = 0; i < counts.length; i++) {
        const item = counts[i]
        const itemProg = easeOut(clamp((time - 0.5 - i * 0.1) / 0.45))
        if (itemProg <= 0) continue
        const ix = startX + slotW * i + slotW / 2
        const iconR = countSize * 0.62
        ctx.save()
        ctx.globalAlpha = inAlpha * itemProg
        ctx.translate(ix, y + countSize * 0.8 + (1 - itemProg) * S * 0.02)
        drawIcon(ctx, i, -countSize * 1.95, 0, iconR, accent)
        ctx.font = '700 ' + countSize + 'px ' + family
        ctx.fillStyle = '#ffffff'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(item.value, -countSize * 0.9, 0)
        if (item.label) {
          ctx.font = '500 ' + Math.round(countSize * 0.78) + 'px ' + family
          ctx.fillStyle = 'rgba(255,255,255,0.52)'
          ctx.textAlign = 'center'
          ctx.fillText(item.label, 0, countSize * 1.25)
        }
        ctx.restore()
      }
    }
    ctx.restore()
    function drawIcon(c, idx, x, y2, rad, color) {
      c.save()
      c.translate(x, y2)
      c.fillStyle = hexA(color, 0.22)
      c.beginPath()
      c.arc(0, 0, rad * 1.35, 0, Math.PI * 2)
      c.fill()
      c.fillStyle = color
      c.strokeStyle = color
      c.lineWidth = Math.max(1.5, rad * 0.18)
      if (idx % 3 === 0) {
        const s = rad * 0.72
        c.beginPath()
        c.moveTo(0, s * 0.85)
        c.bezierCurveTo(-s * 1.35, -s * 0.05, -s * 0.62, -s * 1.18, 0, -s * 0.4)
        c.bezierCurveTo(s * 0.62, -s * 1.18, s * 1.35, -s * 0.05, 0, s * 0.85)
        c.fill()
      } else if (idx % 3 === 1) {
        const s = rad * 0.72
        c.beginPath()
        c.roundRect(-s, -s * 0.82, s * 2, s * 1.45, s * 0.45)
        c.fill()
        c.beginPath()
        c.moveTo(-s * 0.45, s * 0.55)
        c.lineTo(-s * 0.55, s * 1.12)
        c.lineTo(s * 0.12, s * 0.62)
        c.closePath()
        c.fill()
        c.fillStyle = 'rgba(0,0,0,0.35)'
        c.beginPath()
        c.arc(-s * 0.42, 0, s * 0.13, 0, Math.PI * 2)
        c.arc(0, 0, s * 0.13, 0, Math.PI * 2)
        c.arc(s * 0.42, 0, s * 0.13, 0, Math.PI * 2)
        c.fill()
      } else {
        const s = rad * 0.74
        c.beginPath()
        c.moveTo(-s * 0.75, -s * 0.75)
        c.lineTo(s * 0.85, 0)
        c.lineTo(-s * 0.75, s * 0.75)
        c.lineTo(-s * 0.28, 0)
        c.closePath()
        c.fill()
      }
      c.restore()
    }
    function hexA(hex, alpha) {
      const s = String(hex || '#fe2c55').replace('#', '')
      const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
      const n = parseInt(full, 16)
      if (!isFinite(n) || full.length !== 6) return 'rgba(254,44,85,' + alpha + ')'
      const rr = (n >> 16) & 255
      const gg = (n >> 8) & 255
      const bb = n & 255
      return 'rgba(' + rr + ',' + gg + ',' + bb + ',' + alpha + ')'
    }
  },
  dispose() {},
})
`},"builtin/donut-chart":{manifest:rf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const unit = String(p.unit ?? '')
    const centerLabel = String(p.centerLabel ?? '')
    const duration = Math.max(0.2, Number(p.duration ?? 1.4))
    const thickness = clamp(Number(p.thickness ?? 0.28))
    const toNum = function (raw) {
      let s = ''
      const str = String(raw ?? '')
      for (let i = 0; i < str.length; i++) {
        const c = str[i]
        if ((c >= '0' && c <= '9') || c === '.' || c === '-') s += c
      }
      const n = Number(s)
      return isFinite(n) ? Math.max(0, n) : 0
    }
    const rows = []
    const lines = String(p.data ?? '').split('\\n')
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const sep = trimmed.indexOf('|')
      const label = sep >= 0 ? trimmed.slice(0, sep).trim() : trimmed
      const value = sep >= 0 ? toNum(trimmed.slice(sep + 1)) : toNum(trimmed)
      rows.push({ label: label, value: value })
      if (rows.length >= 8) break
    }
    if (rows.length === 0) return
    let total = 0
    for (const r of rows) total += r.value
    if (total <= 0) total = 1
    const palette = [accent, '#f59e0b', '#a78bfa', '#34d399', '#fb7185', '#fde047', '#60a5fa', '#f472b6']
    const alphaIn = easeOut(clamp(time / 0.35))
    const prog = easeOut(clamp(time / duration))
    const title = String(p.title ?? '')
    const portrait = H > W * 1.15
    ctx.save()
    ctx.globalAlpha = alphaIn
    const titleSize = Math.max(18, Math.round(H * 0.055))
    ctx.font = '800 ' + titleSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.textBaseline = 'middle'
    ctx.textAlign = portrait ? 'center' : 'left'
    if (title) ctx.fillText(title, portrait ? W / 2 : W * 0.1, H * 0.15)
    const cx = portrait ? W / 2 : W * 0.33
    const cy = portrait ? H * 0.39 : H * 0.52
    const R = Math.min(W * (portrait ? 0.2 : 0.16), H * 0.25)
    const ringW = R * thickness
    const ringR = R - ringW / 2
    const holeR = ringR - ringW / 2
    ctx.lineWidth = ringW
    ctx.lineCap = 'butt'
    ctx.strokeStyle = 'rgba(255,255,255,0.1)'
    ctx.beginPath()
    ctx.arc(cx, cy, ringR, 0, Math.PI * 2)
    ctx.stroke()
    const gap = rows.length > 1 ? 0.018 : 0
    let start = -Math.PI / 2
    const totalSweep = Math.PI * 2 * prog
    let remaining = totalSweep
    for (let i = 0; i < rows.length; i++) {
      const frac = rows[i].value / total
      const full = frac * Math.PI * 2
      const draw = Math.max(0, Math.min(remaining, full))
      if (draw <= 0.0001) break
      const a0 = start + gap / 2
      const a1 = start + Math.max(0.001, draw - gap / 2)
      ctx.strokeStyle = palette[i % palette.length]
      ctx.beginPath()
      ctx.arc(cx, cy, ringR, a0, a1)
      ctx.stroke()
      remaining -= full
      start += full
    }
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    const centerBig = Math.round(total * prog) + unit
    const maxCenterW = holeR * 1.55
    let bigSize = Math.max(14, Math.round(holeR * 0.62))
    ctx.font = '800 ' + bigSize + 'px ' + family
    while (bigSize > 10 && ctx.measureText(centerBig).width > maxCenterW) {
      bigSize = Math.round(bigSize * 0.92)
      ctx.font = '800 ' + bigSize + 'px ' + family
    }
    const labSize = centerLabel ? Math.max(10, Math.round(holeR * 0.24)) : 0
    const blockH = bigSize + (centerLabel ? labSize * 1.3 : 0)
    const bigY = cy - blockH / 2 + bigSize * 0.5
    ctx.fillStyle = '#ffffff'
    ctx.fillText(centerBig, cx, bigY)
    if (centerLabel) {
      ctx.font = '500 ' + labSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.65)'
      ctx.fillText(centerLabel, cx, bigY + bigSize * 0.5 + labSize * 0.6)
    }
    const legendTop = portrait ? H * 0.58 : cy - (rows.length * Math.min(H * 0.085, 56)) / 2
    const legendX = portrait ? W * 0.16 : W * 0.58
    const legendW = portrait ? W * 0.68 : W * 0.34
    const legendRow = Math.min(H * 0.085, 56)
    const legendText = Math.max(12, Math.round(Math.min(H * 0.042, legendRow * 0.52)))
    for (let i = 0; i < rows.length; i++) {
      const row = rows[i]
      const rp = easeOut(clamp((time - 0.15 - i * 0.06) / 0.5))
      if (rp <= 0) continue
      const ly = legendTop + i * legendRow + legendRow / 2
      const share = Math.round((row.value / total) * 100 * rp)
      ctx.save()
      ctx.globalAlpha = alphaIn * rp
      ctx.fillStyle = palette[i % palette.length]
      ctx.beginPath()
      ctx.roundRect(legendX, ly - legendRow * 0.16, legendText * 0.55, legendRow * 0.32, legendText * 0.12)
      ctx.fill()
      ctx.font = '500 ' + legendText + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.9)'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(row.label, legendX + legendText * 0.95, ly)
      ctx.textAlign = 'right'
      ctx.font = '700 ' + legendText + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.fillText(share + unit, legendX + legendW, ly)
      ctx.restore()
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/glass-card-three":{manifest:pd,code:`
(function () {
  function accentRgba(hex, alpha) {
    const s = String(hex || '#38bdf8').replace('#', '')
    const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
    const n = parseInt(full, 16)
    if (!isFinite(n) || full.length !== 6) return 'rgba(56,189,248,' + alpha + ')'
    return 'rgba(' + ((n >> 16) & 255) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + alpha + ')'
  }

  function roundedShape(T, w, h, r) {
    const s = new T.Shape()
    const x = -w / 2, y = -h / 2
    const rr = Math.min(r, w / 2, h / 2)
    s.moveTo(x + rr, y)
    s.lineTo(x + w - rr, y)
    s.quadraticCurveTo(x + w, y, x + w, y + rr)
    s.lineTo(x + w, y + h - rr)
    s.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    s.lineTo(x + rr, y + h)
    s.quadraticCurveTo(x, y + h, x, y + h - rr)
    s.lineTo(x, y + rr)
    s.quadraticCurveTo(x, y, x + rr, y)
    return s
  }

  function roundRectPath(ctx, x, y, w, h, r) {
    const rr = Math.min(r, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + rr, y)
    ctx.lineTo(x + w - rr, y)
    ctx.quadraticCurveTo(x + w, y, x + w, y + rr)
    ctx.lineTo(x + w, y + h - rr)
    ctx.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    ctx.lineTo(x + rr, y + h)
    ctx.quadraticCurveTo(x, y + h, x, y + h - rr)
    ctx.lineTo(x, y + rr)
    ctx.quadraticCurveTo(x, y, x + rr, y)
    ctx.closePath()
  }

  function faceTexture(T, text, accent, family, aspect) {
    const cw = 1024
    const ch = Math.round(cw / aspect)
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    const pad = Math.round(cw * 0.035)
    const radius = Math.round(cw * 0.075)
    ctx.clearRect(0, 0, cw, ch)

    // frosted glass body: soft white top-left, accent glow bottom-right
    const base = ctx.createLinearGradient(0, 0, cw, ch)
    base.addColorStop(0, 'rgba(255,255,255,0.34)')
    base.addColorStop(0.45, 'rgba(255,255,255,0.10)')
    base.addColorStop(1, 'rgba(255,255,255,0.04)')
    roundRectPath(ctx, pad, pad, cw - pad * 2, ch - pad * 2, radius)
    ctx.fillStyle = base
    ctx.fill()

    ctx.save()
    roundRectPath(ctx, pad, pad, cw - pad * 2, ch - pad * 2, radius)
    ctx.clip()
    const glow = ctx.createRadialGradient(cw * 0.82, ch * 0.86, 10, cw * 0.82, ch * 0.86, cw * 0.78)
    glow.addColorStop(0, accentRgba(accent, 0.62))
    glow.addColorStop(0.55, accentRgba(accent, 0.18))
    glow.addColorStop(1, accentRgba(accent, 0))
    ctx.fillStyle = glow
    ctx.fillRect(0, 0, cw, ch)

    // diagonal glass sheen
    const sheen = ctx.createLinearGradient(cw * 0.1, 0, cw * 0.6, ch)
    sheen.addColorStop(0, 'rgba(255,255,255,0)')
    sheen.addColorStop(0.42, 'rgba(255,255,255,0.20)')
    sheen.addColorStop(0.55, 'rgba(255,255,255,0.03)')
    sheen.addColorStop(1, 'rgba(255,255,255,0)')
    ctx.fillStyle = sheen
    ctx.beginPath()
    ctx.moveTo(cw * 0.16, 0)
    ctx.lineTo(cw * 0.44, 0)
    ctx.lineTo(cw * 0.04, ch)
    ctx.lineTo(cw * -0.24, ch)
    ctx.closePath()
    ctx.fill()
    ctx.restore()

    // glowing rim
    roundRectPath(ctx, pad, pad, cw - pad * 2, ch - pad * 2, radius)
    ctx.lineWidth = Math.max(3, cw * 0.006)
    const rim = ctx.createLinearGradient(0, 0, cw, ch)
    rim.addColorStop(0, 'rgba(255,255,255,0.90)')
    rim.addColorStop(0.45, 'rgba(255,255,255,0.26)')
    rim.addColorStop(0.7, accentRgba(accent, 0.55))
    rim.addColorStop(1, 'rgba(255,255,255,0.70)')
    ctx.strokeStyle = rim
    ctx.stroke()

    // centered title (shrinks to fit)
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    let fontSize = Math.round(ch * 0.27)
    ctx.font = '700 ' + fontSize + 'px ' + family
    const maxW = cw - pad * 2 - cw * 0.18
    const title = String(text ?? '')
    while (title.length > 1 && ctx.measureText(title).width > maxW && fontSize > 24) {
      fontSize = Math.round(fontSize * 0.92)
      ctx.font = '700 ' + fontSize + 'px ' + family
    }
    ctx.shadowColor = 'rgba(0,0,0,0.32)'
    ctx.shadowBlur = Math.round(fontSize * 0.18)
    ctx.shadowOffsetY = Math.round(fontSize * 0.05)
    ctx.fillStyle = '#ffffff'
    ctx.fillText(title, cw / 2, ch * 0.42)
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.shadowOffsetY = 0

    // accent underline
    const textW = ctx.measureText(title).width
    const barW = Math.min(cw * 0.26, Math.max(cw * 0.14, textW * 0.45))
    const barH = Math.max(6, Math.round(ch * 0.03))
    roundRectPath(ctx, cw / 2 - barW / 2, ch * 0.64, barW, barH, barH / 2)
    ctx.fillStyle = accent
    ctx.fill()

    // footer dots
    ctx.fillStyle = 'rgba(255,255,255,0.55)'
    for (let i = -1; i <= 1; i++) {
      ctx.beginPath()
      ctx.arc(cw / 2 + i * cw * 0.028, ch * 0.78, Math.max(3, cw * 0.006), 0, Math.PI * 2)
      ctx.fill()
    }

    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    texture.needsUpdate = true
    return texture
  }

  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing; run timeline_tool preview to copy it')
      this.T = T
      this.width = host.width
      this.height = host.height
      this.params = params
      this.family = host.fontFamily
      if (!this.family) throw new Error('project font is not loaded for this motion component')
      const accent = String(params.accent ?? '#38bdf8')

      const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
      renderer.setPixelRatio(1)
      renderer.setSize(host.width, host.height, false)
      renderer.setClearColor(0x000000, 0)
      this.renderer = renderer

      const scene = new T.Scene()
      const aspect = host.width / host.height
      // keep the whole card inside the frame for landscape and portrait timelines
      const cameraZ = Math.max(2.7, 3.9 / Math.max(0.2, aspect))
      const camera = new T.PerspectiveCamera(38, aspect, 0.1, 100)
      camera.position.set(0, 0, cameraZ)
      this.scene = scene
      this.camera = camera

      const group = new T.Group()
      scene.add(group)
      this.group = group
      this.disposables = []
      this.fades = []

      const W = 2.2
      const H = 1.35
      const D = 0.12
      const shape = roundedShape(T, W, H, 0.16)
      const geometry = new T.ExtrudeGeometry(shape, {
        depth: D,
        bevelEnabled: true,
        bevelThickness: 0.035,
        bevelSize: 0.035,
        bevelSegments: 3,
        curveSegments: 12,
        steps: 1,
      })
      geometry.translate(0, 0, -D / 2)
      const bodyMaterial = new T.MeshStandardMaterial({
        color: new T.Color(accent),
        emissive: new T.Color(accent),
        emissiveIntensity: 0.22,
        roughness: 0.18,
        metalness: 0.12,
        transparent: true,
        opacity: 0.58,
      })
      const body = new T.Mesh(geometry, bodyMaterial)
      group.add(body)
      this.disposables.push(geometry, bodyMaterial)
      this.fades.push({ material: bodyMaterial, base: 0.58 })

      const texture = faceTexture(T, params.title, accent, this.family, W / H)
      const faceGeometry = new T.PlaneGeometry(W, H)
      const faceMaterial = new T.MeshBasicMaterial({ map: texture, transparent: true, depthWrite: false, toneMapped: false })
      const face = new T.Mesh(faceGeometry, faceMaterial)
      face.position.z = D / 2 + 0.045
      face.renderOrder = 2
      group.add(face)
      this.disposables.push(texture, faceGeometry, faceMaterial)
      this.fades.push({ material: faceMaterial, base: 1 })

      const backMaterial = faceMaterial.clone()
      backMaterial.map = texture
      const back = new T.Mesh(faceGeometry, backMaterial)
      back.rotation.y = Math.PI
      back.position.z = -(D / 2 + 0.045)
      back.renderOrder = 2
      group.add(back)
      this.disposables.push(backMaterial)
      this.fades.push({ material: backMaterial, base: 1 })

      const key = new T.DirectionalLight(0xffffff, 2.0)
      key.position.set(3, 4, 5)
      scene.add(key)
      const rimLight = new T.DirectionalLight(new T.Color(accent), 1.4)
      rimLight.position.set(-3, -2, 4)
      scene.add(rimLight)
      scene.add(new T.AmbientLight(0xffffff, 0.75))
    },
    renderFrame(time) {
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const enter = clamp(time / 0.8)
      const ease = 1 - Math.pow(1 - enter, 3)
      const speed = this.params.spin ?? 0.8
      this.group.rotation.y = Math.sin(time * speed) * 0.42 + (1 - ease) * 0.55
      this.group.rotation.x = Math.sin(time * speed * 0.7) * 0.14
      this.group.position.y = Math.sin(time * speed * 0.85) * 0.08
      this.group.scale.setScalar(0.78 + ease * 0.22)
      for (const entry of this.fades ?? []) entry.material.opacity = entry.base * ease
      this.renderer.render(this.scene, this.camera)
    },
    dispose() {
      for (const item of this.disposables ?? []) {
        if (item && typeof item.dispose === 'function') item.dispose()
      }
      this.disposables = []
      this.fades = []
      this.renderer?.dispose?.()
      this.renderer = null
    },
  })
})()
`},"builtin/image-parallax":{manifest:cf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    const load = async function (ref) {
      if (!ref || typeof host.loadImage !== 'function') return null
      try { return await host.loadImage(String(ref)) } catch (_) { return null }
    }
    this.layers = {
      bg: await load(params.background),
      main: await load(params.image),
      fg: await load(params.foreground),
    }
    this.host = host
    this.videoRef = String(params.video ?? '').trim()
  },
  async renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const smooth = function (t) { return t * t * (3 - 2 * t) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const move = String(p.move ?? 'push-in')
    const strength = Math.max(0.1, Math.min(3, Number(p.strength ?? 1)))
    const duration = Math.max(0.1, Number(p.duration ?? 4))
    const dim = clamp(Number(p.dim ?? 0.12))
    const k = smooth(clamp(time / duration))
    let zoom = 1
    let panX = 0
    let panY = 0
    if (move === 'push-in') zoom = 1 + 0.26 * strength * k
    else if (move === 'pull-out') zoom = 1 + 0.26 * strength * (1 - k)
    else if (move === 'pan-left') panX = (0.5 - k) * 0.14 * strength
    else if (move === 'pan-right') panX = (k - 0.5) * 0.14 * strength
    else {
      zoom = 1 + 0.12 * strength * k
      panX = Math.sin(time * 0.35) * 0.03 * strength
      panY = (k - 0.5) * 0.05 * strength
    }
    const drawLayer = function (img, depth, contain) {
      if (!img) return
      const sc = 1 + (zoom - 1) * depth
      const ox = panX * depth * W
      const oy = panY * depth * H
      const fit = contain ? Math.min(W / img.width, H / img.height) : Math.max(W / img.width, H / img.height)
      const dw = img.width * fit * sc
      const dh = img.height * fit * sc
      ctx.drawImage(img, (W - dw) / 2 + ox, (H - dh) / 2 + oy, dw, dh)
    }
    const layers = this.layers || {}
    if (layers.bg) {
      drawLayer(layers.bg, 0.55, false)
    } else {
      const g = ctx.createLinearGradient(0, 0, W, H)
      g.addColorStop(0, '#0b1220')
      g.addColorStop(0.6, '#111827')
      g.addColorStop(1, accent)
      ctx.fillStyle = g
      ctx.fillRect(0, 0, W, H)
    }
    let videoFrame = null
    if (this.videoRef && this.host && typeof this.host.videoFrame === 'function') {
      try { videoFrame = await this.host.videoFrame(this.videoRef, time) } catch (_) { videoFrame = null }
    }
    if (videoFrame) {
      drawLayer(videoFrame, 1, false)
      if (typeof videoFrame.close === 'function') videoFrame.close()
    } else if (layers.main) {
      drawLayer(layers.main, 1, false)
    } else {
      ctx.save()
      ctx.strokeStyle = accent
      ctx.lineWidth = Math.max(2, Math.min(W, H) * 0.008)
      ctx.beginPath()
      ctx.arc(W / 2, H * 0.42, Math.min(W, H) * 0.13, 0, Math.PI * 2)
      ctx.stroke()
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.font = '700 ' + Math.round(Math.min(W, H) * 0.06) + 'px ' + family
      ctx.fillText('IMAGE PARALLAX', W / 2, H * 0.42)
      ctx.restore()
    }
    if (dim > 0) {
      ctx.fillStyle = 'rgba(0,0,0,' + dim.toFixed(3) + ')'
      ctx.fillRect(0, 0, W, H)
    }
    if (layers.fg) drawLayer(layers.fg, 1.55, true)
    const vg = ctx.createRadialGradient(W / 2, H / 2, Math.min(W, H) * 0.34, W / 2, H / 2, Math.max(W, H) * 0.78)
    vg.addColorStop(0, 'rgba(0,0,0,0)')
    vg.addColorStop(1, 'rgba(0,0,0,0.42)')
    ctx.fillStyle = vg
    ctx.fillRect(0, 0, W, H)
  },
  dispose() {
    const layers = this.layers || {}
    for (const key of ['bg', 'main', 'fg']) {
      const img = layers[key]
      if (img && typeof img.close === 'function') img.close()
    }
    this.layers = null
  },
})
`},"builtin/interview-split":{manifest:wf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.host = host
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    const load = async function (ref) {
      if (!ref || typeof host.loadImage !== 'function') return null
      try { return await host.loadImage(String(ref)) } catch (_) { return null }
    }
    this.leftImage = await load(params.leftImage)
    this.rightImage = await load(params.rightImage)
    const segments = []
    const tokens = String(params.speakers ?? '').split(',')
    for (const tokenRaw of tokens) {
      const token = tokenRaw.trim()
      if (!token) continue
      const colon = token.indexOf(':')
      if (colon < 0) continue
      const sideRaw = token.slice(0, colon).trim().toLowerCase()
      const range = token.slice(colon + 1).trim()
      const dash = range.indexOf('-')
      if (dash <= 0) continue
      const a = Number(range.slice(0, dash).trim())
      const b = Number(range.slice(dash + 1).trim())
      if (!isFinite(a) || !isFinite(b) || b <= a) continue
      const side = sideRaw === 'r' || sideRaw === 'right' || sideRaw === '右' ? 'right' : 'left'
      segments.push({ side: side, a: a, b: b })
      if (segments.length >= 32) break
    }
    this.segments = segments
  },
  dispose() {
    if (this.leftImage && typeof this.leftImage.close === 'function') this.leftImage.close()
    if (this.rightImage && typeof this.rightImage.close === 'function') this.rightImage.close()
    this.leftImage = null
    this.rightImage = null
  },
  async renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const host = this.host
    const p = this.params
    const self = this
    const fetchFrame = async function (ref) {
      if (!ref || !host || typeof host.videoFrame !== 'function') return null
      try { return await host.videoFrame(String(ref), time) } catch (_) { return null }
    }
    let leftFrame = null
    let rightFrame = null
    try {
      const pair = await Promise.all([fetchFrame(p.leftVideo), fetchFrame(p.rightVideo)])
      leftFrame = pair[0]
      rightFrame = pair[1]
      draw.call(self, ctx, leftFrame, rightFrame)
    } finally {
      if (leftFrame && typeof leftFrame.close === 'function') leftFrame.close()
      if (rightFrame && typeof rightFrame.close === 'function') rightFrame.close()
    }
    function draw(c, lf, rf) {
      const W = self.width
      const H = self.height
      const family = self.family
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
      const back = function (t) {
        if (t <= 0) return 0
        if (t >= 1) return 1
        const c1 = 1.70158
        const c3 = c1 + 1
        return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
      }
      c.clearRect(0, 0, W, H)
      const S = Math.min(W, H)
      const accent = String(p.accent ?? '#38bdf8')
      const duration = Math.max(0.2, Number(p.duration ?? 1))
      const layout = String(p.layout ?? 'auto')
      const horizontal = layout === 'horizontal' || (layout === 'auto' && W >= H)
      const title = String(p.title ?? '').trim()
      const showWave = p.showWave !== false
      const dimInactive = Math.max(0, Math.min(0.8, Number(p.dimInactive ?? 0.45)))
      const leftName = String(p.leftName ?? '')
      const leftRole = String(p.leftRole ?? '')
      const rightName = String(p.rightName ?? '')
      const rightRole = String(p.rightRole ?? '')
      const aIn = easeOut(clamp(time / 0.35))
      const marginX = W * 0.06
      let top = H * 0.07
      if (title) {
        let ts = Math.max(18, Math.round(Math.min(S * 0.055, W * 0.06)))
        c.font = '800 ' + ts + 'px ' + family
        while (ts > 14 && c.measureText(title).width > W - marginX * 2) {
          ts -= 2
          c.font = '800 ' + ts + 'px ' + family
        }
        c.fillStyle = '#ffffff'
        c.textAlign = 'left'
        c.textBaseline = 'middle'
        c.shadowColor = 'rgba(0,0,0,0.45)'
        c.shadowBlur = S * 0.025
        c.fillText(title, marginX, top + ts * 0.55)
        c.shadowColor = 'transparent'
        c.shadowBlur = 0
        const uw = S * 0.09 * easeOut(clamp(time / 0.55))
        c.fillStyle = accent
        c.beginPath()
        c.roundRect(marginX, top + ts * 1.3, uw, Math.max(3, S * 0.006), S * 0.003)
        c.fill()
        top += ts * 1.9
      } else {
        top = H * 0.09
      }
      const bottom = H * 0.9
      let leftRect = null
      let rightRect = null
      const gap = Math.max(12, S * 0.035)
      if (horizontal) {
        const paneW = (W - marginX * 2 - gap) / 2
        const paneH = bottom - top
        leftRect = { x: marginX, y: top, w: paneW, h: paneH }
        rightRect = { x: marginX + paneW + gap, y: top, w: paneW, h: paneH }
      } else {
        const paneW = W - marginX * 2
        const paneH = (bottom - top - gap) / 2
        leftRect = { x: marginX, y: top, w: paneW, h: paneH }
        rightRect = { x: marginX, y: top + paneH + gap, w: paneW, h: paneH }
      }
      const highlight = String(p.highlight ?? 'schedule')
      let active = 'none'
      if (highlight === 'left' || highlight === 'right') {
        active = highlight
      } else if (highlight === 'schedule') {
        const segs = self.segments || []
        for (const seg of segs) {
          if (time >= seg.a && time < seg.b) {
            active = seg.side
            break
          }
        }
      }
      c.save()
      c.globalAlpha = aIn
      if (horizontal) {
        const grad = c.createLinearGradient(0, top + gap, 0, bottom - gap)
        grad.addColorStop(0, hexA(accent, 0))
        grad.addColorStop(0.5, hexA(accent, 0.42))
        grad.addColorStop(1, hexA(accent, 0))
        c.fillStyle = grad
        const midX = W / 2
        c.fillRect(midX - Math.max(1, S * 0.0015), top + gap, Math.max(2, S * 0.003), bottom - top - gap * 2)
        const r = Math.max(8, S * 0.02)
        c.fillStyle = 'rgba(8,12,24,0.92)'
        c.beginPath()
        c.arc(midX, top + (bottom - top) / 2, r, 0, Math.PI * 2)
        c.fill()
        c.strokeStyle = accent
        c.lineWidth = Math.max(1.5, S * 0.003)
        c.stroke()
        c.fillStyle = accent
        c.beginPath()
        c.arc(midX, top + (bottom - top) / 2, r * 0.32, 0, Math.PI * 2)
        c.fill()
      } else {
        const midY = top + (bottom - top) / 2
        const grad = c.createLinearGradient(marginX, 0, W - marginX, 0)
        grad.addColorStop(0, hexA(accent, 0))
        grad.addColorStop(0.5, hexA(accent, 0.42))
        grad.addColorStop(1, hexA(accent, 0))
        c.fillStyle = grad
        c.fillRect(marginX, midY - Math.max(1, S * 0.0015), W - marginX * 2, Math.max(2, S * 0.003))
        const r = Math.max(8, S * 0.02)
        c.fillStyle = 'rgba(8,12,24,0.92)'
        c.beginPath()
        c.arc(W / 2, midY, r, 0, Math.PI * 2)
        c.fill()
        c.strokeStyle = accent
        c.lineWidth = Math.max(1.5, S * 0.003)
        c.stroke()
        c.fillStyle = accent
        c.beginPath()
        c.arc(W / 2, midY, r * 0.32, 0, Math.PI * 2)
        c.fill()
      }
      c.restore()
      const enterL = easeOut(clamp(time / duration))
      const enterR = easeOut(clamp((time - 0.1) / duration))
      drawPanel(c, leftRect, lf, self.leftImage, leftName, leftRole, active === 'left', active !== 'none' && active !== 'left', 'left', enterL)
      drawPanel(c, rightRect, rf, self.rightImage, rightName, rightRole, active === 'right', active !== 'none' && active !== 'right', 'right', enterR)
      function roundPath(cc, x, y, w, h, r) {
        const rr = Math.min(r, w / 2, h / 2)
        cc.beginPath()
        cc.moveTo(x + rr, y)
        cc.lineTo(x + w - rr, y)
        cc.quadraticCurveTo(x + w, y, x + w, y + rr)
        cc.lineTo(x + w, y + h - rr)
        cc.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
        cc.lineTo(x + rr, y + h)
        cc.quadraticCurveTo(x, y + h, x, y + h - rr)
        cc.lineTo(x, y + rr)
        cc.quadraticCurveTo(x, y, x + rr, y)
        cc.closePath()
      }
      function drawPanel(c, rect, frame, fallback, name, role, isActive, isInactive, side, enter) {
        if (enter <= 0) return
        const px = rect.x
        const py = rect.y
        const pw = rect.w
        const ph = rect.h
        const shift = (1 - enter) * S * 0.055
        const dx = horizontal ? (side === 'left' ? -shift : shift) : 0
        const dy = horizontal ? 0 : (side === 'left' ? -shift : shift)
        const radius = S * 0.035
        const pad = Math.max(10, Math.min(pw, ph) * 0.055)
        c.save()
        c.globalAlpha = aIn * enter
        c.translate(dx, dy)
        c.save()
        roundPath(c, px, py, pw, ph, radius)
        c.clip()
        const bg = c.createLinearGradient(px, py, px + pw, py + ph)
        bg.addColorStop(0, 'rgba(30,41,59,0.96)')
        bg.addColorStop(1, 'rgba(12,18,34,0.96)')
        c.fillStyle = bg
        c.fillRect(px, py, pw, ph)
        const bmp = frame || fallback
        if (bmp) {
          const fit = Math.max(pw / bmp.width, ph / bmp.height)
          const dw = bmp.width * fit
          const dh = bmp.height * fit
          c.drawImage(bmp, px + (pw - dw) / 2, py + (ph - dh) / 2, dw, dh)
        } else {
          const initial = (name || '?').trim().charAt(0) || '?'
          c.font = '900 ' + Math.round(Math.min(pw, ph) * 0.3) + 'px ' + family
          c.fillStyle = 'rgba(255,255,255,0.14)'
          c.textAlign = 'center'
          c.textBaseline = 'middle'
          c.fillText(initial, px + pw / 2, py + ph / 2)
        }
        const shade = c.createLinearGradient(0, py + ph * 0.48, 0, py + ph)
        shade.addColorStop(0, 'rgba(3,7,18,0)')
        shade.addColorStop(1, 'rgba(3,7,18,0.86)')
        c.fillStyle = shade
        c.fillRect(px, py + ph * 0.48, pw, ph * 0.52)
        c.restore()
        if (isInactive && dimInactive > 0) {
          c.save()
          roundPath(c, px, py, pw, ph, radius)
          c.clip()
          c.fillStyle = 'rgba(2,6,16,' + dimInactive + ')'
          c.fillRect(px, py, pw, ph)
          c.restore()
        }
        if (isActive) {
          c.save()
          c.shadowColor = hexA(accent, 0.6)
          c.shadowBlur = S * 0.05
          c.strokeStyle = accent
          c.lineWidth = Math.max(3, S * 0.006)
          roundPath(c, px, py, pw, ph, radius)
          c.stroke()
          c.restore()
        } else {
          c.lineWidth = Math.max(1, S * 0.0018)
          c.strokeStyle = 'rgba(255,255,255,0.16)'
          roundPath(c, px, py, pw, ph, radius)
          c.stroke()
        }
        const nameSize0 = Math.max(14, Math.round(Math.min(pw * 0.085, ph * 0.1, S * 0.038)))
        const roleSize0 = Math.max(11, Math.round(nameSize0 * 0.62))
        let nameSize = nameSize0
        c.font = '800 ' + nameSize + 'px ' + family
        const maxNameW = pw - pad * 2
        while (nameSize > 11 && c.measureText(name).width > maxNameW) {
          nameSize -= 1
          c.font = '800 ' + nameSize + 'px ' + family
        }
        let roleSize = roleSize0
        c.font = '500 ' + roleSize + 'px ' + family
        while (roleSize > 9 && c.measureText(role).width > maxNameW) {
          roleSize -= 1
          c.font = '500 ' + roleSize + 'px ' + family
        }
        let ny = py + ph - pad
        if (role) {
          c.font = '500 ' + roleSize + 'px ' + family
          c.fillStyle = 'rgba(255,255,255,0.76)'
          c.textAlign = 'left'
          c.textBaseline = 'middle'
          c.fillText(role, px + pad, ny - roleSize * 0.5)
          ny -= roleSize * 1.45
        }
        c.font = '800 ' + nameSize + 'px ' + family
        c.fillStyle = '#ffffff'
        c.shadowColor = 'rgba(0,0,0,0.5)'
        c.shadowBlur = S * 0.016
        c.textAlign = 'left'
        c.textBaseline = 'middle'
        c.fillText(name, px + pad, ny - nameSize * 0.5)
        c.shadowColor = 'transparent'
        c.shadowBlur = 0
        if (isActive) {
          const pillPop = back(clamp((time - 0.25) / 0.4))
          if (pillPop > 0) {
            const ps = Math.max(10, Math.round(S * 0.024))
            c.font = '800 ' + ps + 'px ' + family
            const label = '发言中'
            const dotR = ps * 0.22
            const pillH = ps * 1.9
            const pillW = c.measureText(label).width + ps * 1.6 + dotR * 2
            const bx = px + pad
            const by = py + pad
            c.save()
            c.translate(bx + pillW / 2, by + pillH / 2)
            c.scale(pillPop, pillPop)
            c.fillStyle = accent
            c.beginPath()
            c.roundRect(-pillW / 2, -pillH / 2, pillW, pillH, pillH / 2)
            c.fill()
            c.fillStyle = '#071018'
            c.beginPath()
            c.arc(-pillW / 2 + ps * 0.95, 0, dotR * (0.7 + 0.3 * Math.sin(time * 5)), 0, Math.PI * 2)
            c.fill()
            c.fillStyle = '#071018'
            c.textAlign = 'left'
            c.textBaseline = 'middle'
            c.fillText(label, -pillW / 2 + ps * 1.45, ps * 0.04)
            c.restore()
          }
          if (showWave) {
            const bars = 4
            const barW = Math.max(3, S * 0.006)
            const barGap = Math.max(2, barW * 0.55)
            const maxH = Math.max(12, S * 0.04)
            const totalW = bars * barW + (bars - 1) * barGap
            const wx = px + pw - pad - totalW
            const wy = py + pad + maxH
            c.save()
            for (let b = 0; b < bars; b++) {
              const wave = 0.35 + 0.65 * Math.abs(Math.sin(time * 5.2 + b * 1.35))
              const bh = Math.max(barW, maxH * wave)
              c.fillStyle = accent
              c.beginPath()
              c.roundRect(wx + b * (barW + barGap), wy - bh, barW, bh, barW / 2)
              c.fill()
            }
            c.restore()
          }
        }
        c.restore()
      }
      function hexA(hex, a) {
        const s = String(hex || '#38bdf8').replace('#', '')
        const full = s.length === 3 ? s.split('').map(function (ch) { return ch + ch }).join('') : s
        const nn = parseInt(full, 16)
        if (!isFinite(nn) || full.length !== 6) return 'rgba(56,189,248,' + a + ')'
        return 'rgba(' + ((nn >> 16) & 255) + ',' + ((nn >> 8) & 255) + ',' + (nn & 255) + ',' + a + ')'
      }
    }
  },
  dispose() {},
})
`},"builtin/karaoke-caption":{manifest:bd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    ctx.clearRect(0, 0, W, H)
    const text = String(p.text ?? '').split('\\n').join(' ').trim()
    if (!text) return
    const accent = String(p.accent ?? '#fde047')
    const activeText = String(p.highlightColor ?? '#111827')
    const duration = Math.max(0.2, Number(p.duration ?? 4))
    const mode = String(p.mode ?? 'box')
    const maxW = W * clamp(Number(p.maxWidth ?? 0.82))
    const isWordChar = function (code) {
      return (code >= 48 && code <= 57) || (code >= 65 && code <= 90) || (code >= 97 && code <= 122) || code === 95 || code === 39 || code === 45
    }
    const tokens = []
    let i = 0
    while (i < text.length) {
      const code = text.charCodeAt(i)
      if (code === 32 || code === 9) {
        tokens.push({ text: ' ', space: true, weight: 0.35 })
        i += 1
        continue
      }
      if (isWordChar(code)) {
        let j = i + 1
        while (j < text.length && isWordChar(text.charCodeAt(j))) j += 1
        const word = text.slice(i, j)
        tokens.push({ text: word, space: false, weight: Math.max(1, word.length * 0.55) })
        i = j
        continue
      }
      tokens.push({ text: text[i], space: false, weight: code >= 0x2e80 ? 1 : 0.4 })
      i += 1
    }
    let size = Math.max(18, Math.round(H * 0.062))
    let lines = []
    for (let attempt = 0; attempt < 14; attempt++) {
      ctx.font = '700 ' + size + 'px ' + family
      lines = [[]]
      let lineW = 0
      for (const tok of tokens) {
        if (tok.space && lines[lines.length - 1].length === 0) continue
        tok.width = ctx.measureText(tok.text).width
        const isPunct = !tok.space && tok.text.length === 1 && '，。！？、；：,.!?;:）)]】》”’.'.indexOf(tok.text) >= 0
        if (!tok.space && lineW > 0 && lineW + tok.width > maxW && !isPunct && lines[lines.length - 1].length > 0) {
          lines.push([])
          lineW = 0
        }
        if (tok.space && lineW === 0) continue
        lines[lines.length - 1].push(tok)
        lineW += tok.width
      }
      lines = lines.filter(function (line) { return line.length > 0 })
      if (lines.length <= 2 || size <= Math.max(16, H * 0.036)) break
      size = Math.round(size * 0.92)
    }
    if (lines.length === 0) return
    let totalWeight = 0
    for (const tok of tokens) totalWeight += tok.weight
    const totalDur = duration * 0.94
    let cursor = 0
    for (const tok of tokens) {
      tok.t0 = totalWeight > 0 ? cursor / totalWeight * totalDur : 0
      cursor += tok.weight
      tok.t1 = totalWeight > 0 ? cursor / totalWeight * totalDur : totalDur
    }
    const lineH = size * 1.38
    const blockH = lines.length * lineH
    const top = H * 0.9 - blockH
    ctx.textBaseline = 'middle'
    ctx.textAlign = 'left'
    for (let li = 0; li < lines.length; li++) {
      const line = lines[li]
      let lineW = 0
      for (const tok of line) lineW += tok.width
      let x = (W - lineW) / 2
      const cy = top + li * lineH + lineH / 2
      for (const tok of line) {
        const w = tok.width
        if (tok.space) {
          x += w
          continue
        }
        const past = time >= tok.t1
        const active = time >= tok.t0 && time < tok.t1
        const boxed = active && mode === 'box'
        const pop = active && mode === 'pop'
        const span = Math.max(0.01, tok.t1 - tok.t0)
        const local = clamp((time - tok.t0) / span)
        const alpha = active || past ? 1 : 0.42
        const color = boxed ? activeText : active ? accent : past ? '#ffffff' : 'rgba(255,255,255,0.82)'
        ctx.save()
        ctx.globalAlpha = alpha
        if (boxed) {
          const padX = size * 0.16
          const padY = size * 0.12
          ctx.fillStyle = accent
          ctx.beginPath()
          ctx.roundRect(x - padX, cy - size * 0.56 - padY, w + padX * 2, size * 1.12 + padY * 2, size * 0.24)
          ctx.fill()
        }
        ctx.fillStyle = color
        ctx.font = '700 ' + size + 'px ' + family
        if (!boxed) {
          ctx.shadowColor = 'rgba(0,0,0,0.6)'
          ctx.shadowBlur = size * 0.22
          ctx.shadowOffsetY = size * 0.05
        }
        if (pop) {
          const sc = 1 + 0.16 * Math.sin(local * Math.PI)
          ctx.translate(x + w / 2, cy)
          ctx.scale(sc, sc)
          ctx.fillText(tok.text, -w / 2, 0)
        } else {
          ctx.fillText(tok.text, x, cy)
        }
        ctx.restore()
        x += w
      }
    }
  },
  dispose() {},
})
`},"builtin/kinetic-title":{manifest:Td,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    ctx.clearRect(0, 0, W, H)
    const headline = String(p.headline ?? '').trim()
    if (!headline) return
    const highlight = String(p.highlight ?? '').trim()
    const subline = String(p.subline ?? '').trim()
    const accent = String(p.accent ?? '#f59e0b')
    const mode = String(p.mode ?? 'mask')
    const duration = Math.max(0.2, Number(p.duration ?? 1.2))
    const hStart = highlight ? headline.indexOf(highlight) : -1
    const hEnd = hStart >= 0 ? hStart + highlight.length : -1
    const isWordChar = function (code) {
      return (code >= 48 && code <= 57) || (code >= 65 && code <= 90) || (code >= 97 && code <= 122) || code === 95 || code === 39 || code === 45
    }
    const tokens = []
    let pos = 0
    while (pos < headline.length) {
      const code = headline.charCodeAt(pos)
      if (code === 32 || code === 9) {
        tokens.push({ text: ' ', start: pos, end: pos + 1, space: true })
        pos += 1
        continue
      }
      if (isWordChar(code)) {
        let j = pos + 1
        while (j < headline.length && isWordChar(headline.charCodeAt(j))) j += 1
        tokens.push({ text: headline.slice(pos, j), start: pos, end: j, space: false })
        pos = j
        continue
      }
      tokens.push({ text: headline[pos], start: pos, end: pos + 1, space: false })
      pos += 1
    }
    for (const tok of tokens) {
      tok.accent = hStart >= 0 && tok.start < hEnd && tok.end > hStart
    }
    const maxW = W * 0.84
    let size = Math.max(22, Math.round(H * 0.15))
    let lines = []
    for (let attempt = 0; attempt < 30; attempt++) {
      ctx.font = '800 ' + size + 'px ' + family
      lines = [[]]
      let lineW = 0
      for (const tok of tokens) {
        tok.width = ctx.measureText(tok.text).width
        if (tok.space && lines[lines.length - 1].length === 0) continue
        if (!tok.space && lineW > 0 && lineW + tok.width > maxW) {
          lines.push([])
          lineW = 0
        }
        lines[lines.length - 1].push(tok)
        lineW += tok.width
      }
      lines = lines.filter(function (line) { return line.length > 0 })
      if (lines.length <= 2 && size <= H * 0.16) break
      if (size <= Math.max(20, H * 0.055)) break
      size = Math.round(size * 0.94)
    }
    const lineH = size * 1.15
    const blockH = lines.length * lineH
    const centerY = subline ? H * 0.43 : H * 0.48
    const top = centerY - blockH / 2
    const baseDelay = 0.045
    const tokenDur = Math.max(0.25, duration * 0.55)
    let index = 0
    ctx.textBaseline = 'middle'
    ctx.textAlign = 'left'
    for (let li = 0; li < lines.length; li++) {
      const line = lines[li]
      let lineW = 0
      for (const tok of line) lineW += tok.width
      let x = (W - lineW) / 2
      const cy = top + li * lineH + lineH / 2
      for (const tok of line) {
        const w = tok.width
        if (tok.space) {
          x += w
          index += 1
          continue
        }
        const delay = index * baseDelay
        const prog = clamp((time - delay) / tokenDur)
        const eased = easeOut(prog)
        ctx.save()
        ctx.font = '800 ' + size + 'px ' + family
        ctx.fillStyle = tok.accent ? accent : '#ffffff'
        ctx.shadowColor = 'rgba(0,0,0,0.45)'
        ctx.shadowBlur = size * 0.16
        ctx.shadowOffsetY = size * 0.05
        if (mode === 'mask') {
          ctx.beginPath()
          ctx.rect(x - size * 0.06, cy - lineH * 0.58, w + size * 0.12, lineH * 1.16)
          ctx.clip()
          const offY = (1 - eased) * size * 1.25
          ctx.globalAlpha = clamp(prog * 2.5)
          ctx.fillText(tok.text, x, cy + offY)
        } else if (mode === 'slide') {
          const dir = index % 2 === 0 ? -1 : 1
          ctx.globalAlpha = eased
          ctx.fillText(tok.text, x + (1 - eased) * dir * size * 0.9, cy + (1 - eased) * size * 0.25)
        } else {
          const sc = 0.55 + 0.45 * back(prog)
          ctx.globalAlpha = clamp(prog * 2.2)
          ctx.translate(x + w / 2, cy)
          ctx.scale(sc, sc)
          ctx.fillText(tok.text, -w / 2, 0)
        }
        ctx.restore()
        x += w
        index += 1
      }
    }
    const underlineProg = easeOut(clamp((time - duration * 0.55) / Math.max(0.2, duration * 0.45)))
    const barY = top + blockH + size * 0.22
    const barH = Math.max(4, size * 0.075)
    const barW = Math.min(W * 0.24, size * 2.6) * underlineProg
    if (barW > 0.5) {
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(W / 2 - barW / 2, barY, barW, barH, barH / 2)
      ctx.fill()
    }
    if (subline) {
      const subProg = easeOut(clamp((time - duration * 0.7) / Math.max(0.25, duration * 0.5)))
      if (subProg > 0) {
        const subSize = Math.max(14, Math.round(H * 0.042))
        ctx.save()
        ctx.globalAlpha = subProg
        ctx.font = '500 ' + subSize + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.82)'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(subline, W / 2, barY + barH + subSize * 1.4 + (1 - subProg) * subSize * 0.5)
        ctx.restore()
      }
    }
  },
  dispose() {},
})
`},"builtin/kpi-dashboard":{manifest:xf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.bg = null
    if (params.background && typeof host.loadImage === 'function') {
      try { this.bg = await host.loadImage(String(params.background)) } catch (_) { this.bg = null }
    }
    const metrics = []
    const lines = String(params.metrics ?? '').split(String.fromCharCode(10))
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const parts = trimmed.split('|')
      const label = (parts[0] ?? '').trim()
      const valueRaw = (parts[1] ?? '').trim()
      const unit = (parts[2] ?? '').trim()
      const delta = (parts[3] ?? '').trim()
      let num = NaN
      let decimals = 0
      const cleaned = valueRaw.replace(/,/g, '')
      if (cleaned !== '' && isFinite(Number(cleaned))) {
        num = Number(cleaned)
        const dot = cleaned.indexOf('.')
        if (dot >= 0) decimals = Math.min(2, cleaned.length - dot - 1)
      }
      metrics.push({ label: label, valueRaw: valueRaw, num: num, decimals: decimals, unit: unit, delta: delta })
      if (metrics.length >= 12) break
    }
    this.metrics = metrics
  },
  dispose() {
    if (this.bg && typeof this.bg.close === 'function') this.bg.close()
    this.bg = null
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const S = Math.min(W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const duration = Math.max(0.2, Number(p.duration ?? 2.2))
    const cols = Math.max(1, Math.min(4, Math.round(Number(p.columns ?? 2))))
    const showTrend = p.showTrend !== false
    const metrics = this.metrics || []
    const title = String(p.title ?? '').trim()
    const aIn = easeOut(clamp(time / 0.4))
    ctx.save()
    ctx.globalAlpha = aIn
    if (this.bg) {
      const fit = Math.max(W / this.bg.width, H / this.bg.height)
      const dw = this.bg.width * fit
      const dh = this.bg.height * fit
      ctx.drawImage(this.bg, (W - dw) / 2, (H - dh) / 2, dw, dh)
      ctx.fillStyle = 'rgba(4,8,18,0.62)'
      ctx.fillRect(0, 0, W, H)
    } else if (p.showBackdrop !== false) {
      const bg = ctx.createLinearGradient(0, 0, W, H)
      bg.addColorStop(0, 'rgba(7,12,24,0.94)')
      bg.addColorStop(0.55, 'rgba(10,17,34,0.92)')
      bg.addColorStop(1, 'rgba(5,9,20,0.96)')
      ctx.fillStyle = bg
      ctx.fillRect(0, 0, W, H)
      const glow = ctx.createRadialGradient(W * 0.85, H * 0.1, 0, W * 0.85, H * 0.1, S * 0.9)
      glow.addColorStop(0, hexA(accent, 0.18))
      glow.addColorStop(1, hexA(accent, 0))
      ctx.fillStyle = glow
      ctx.fillRect(0, 0, W, H)
      ctx.strokeStyle = 'rgba(255,255,255,0.035)'
      ctx.lineWidth = 1
      const step = S * 0.12
      for (let gx = -H; gx < W + H; gx += step) {
        ctx.beginPath()
        ctx.moveTo(gx, 0)
        ctx.lineTo(gx + H, H)
        ctx.stroke()
      }
    }
    const marginX = W * 0.08
    const top = H * 0.08
    const titleSize = Math.max(20, Math.round(Math.min(S * 0.058, W * 0.065)))
    let cursorY = top
    if (title) {
      let ts = titleSize
      ctx.font = '800 ' + ts + 'px ' + family
      while (ts > 14 && ctx.measureText(title).width > W - marginX * 2) {
        ts -= 2
        ctx.font = '800 ' + ts + 'px ' + family
      }
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(title, marginX, cursorY + ts * 0.6)
      const lineW = S * 0.09 * easeOut(clamp(time / 0.55))
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(marginX, cursorY + ts * 1.28, lineW, Math.max(3, S * 0.006), S * 0.003)
      ctx.fill()
      cursorY += ts * 1.85
    }
    const gridTop = cursorY + S * 0.02
    const gridBottom = H * 0.91
    const gridH = Math.max(60, gridBottom - gridTop)
    const gridW = W - marginX * 2
    const n = metrics.length
    if (n > 0) {
      const rowsCount = Math.ceil(n / cols)
      const gap = Math.max(8, S * 0.022)
      const cardW = (gridW - gap * (cols - 1)) / cols
      const cardH = (gridH - gap * (rowsCount - 1)) / rowsCount
      const radius = Math.min(cardW, cardH) * 0.1
      for (let i = 0; i < n; i++) {
        const m = metrics[i]
        const col = i % cols
        const row = Math.floor(i / cols)
        const cx = marginX + col * (cardW + gap)
        const cy = gridTop + row * (cardH + gap)
        const delay = 0.15 + i * 0.09
        const cardIn = easeOut(clamp((time - delay) / 0.45))
        if (cardIn <= 0) continue
        const countProg = easeOut(clamp((time - delay - 0.1) / duration))
        ctx.save()
        ctx.globalAlpha = aIn * cardIn
        ctx.translate(0, (1 - cardIn) * S * 0.035)
        const cardBg = ctx.createLinearGradient(cx, cy, cx, cy + cardH)
        cardBg.addColorStop(0, 'rgba(255,255,255,0.095)')
        cardBg.addColorStop(1, 'rgba(255,255,255,0.045)')
        ctx.fillStyle = cardBg
        ctx.beginPath()
        ctx.roundRect(cx, cy, cardW, cardH, radius)
        ctx.fill()
        ctx.lineWidth = Math.max(1, S * 0.0016)
        ctx.strokeStyle = 'rgba(255,255,255,0.13)'
        ctx.stroke()
        ctx.fillStyle = accent
        ctx.beginPath()
        ctx.roundRect(cx + radius * 0.55, cy + radius * 0.55, radius * 0.95, Math.max(3, radius * 0.18), radius * 0.09)
        ctx.fill()
        const pad = Math.max(8, Math.min(cardW, cardH) * 0.11)
        const labelSize = Math.max(11, Math.round(Math.min(cardW * 0.095, cardH * 0.14)))
        ctx.font = '600 ' + labelSize + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.68)'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        let labelText = m.label
        while (labelSize > 9 && ctx.measureText(labelText).width > cardW - pad * 2) {
          labelText = labelText.slice(0, -2)
          if (!labelText) break
        }
        if (labelText && labelText !== m.label) labelText += '…'
        ctx.fillText(labelText, cx + pad, cy + pad + labelSize * 0.75)
        if (showTrend && m.delta) {
          const chipSize = Math.max(9, Math.round(labelSize * 0.78))
          ctx.font = '700 ' + chipSize + 'px ' + family
          const deltaW = ctx.measureText(m.delta).width + chipSize * 2.5
          const chipH = chipSize * 1.75
          const chipX = cx + cardW - pad - deltaW
          const chipY = cy + pad + labelSize * 0.75 - chipH / 2
          const neg = m.delta.trim().charAt(0) === '-'
          const neutral = !neg && m.delta.trim().charAt(0) !== '+'
          const dc = neg ? '#f87171' : neutral ? 'rgba(255,255,255,0.75)' : '#34d399'
          ctx.fillStyle = hexA(neg ? '#f87171' : neutral ? '#ffffff' : '#34d399', 0.14)
          ctx.beginPath()
          ctx.roundRect(chipX, chipY, deltaW, chipH, chipH / 2)
          ctx.fill()
          ctx.fillStyle = dc
          ctx.textAlign = 'center'
          ctx.textBaseline = 'middle'
          const arrow = neg ? '▼ ' : neutral ? '' : '▲ '
          ctx.fillText(arrow + m.delta, chipX + deltaW / 2, chipY + chipH / 2 + chipSize * 0.04)
        }
        const pct = easeOut(clamp((time - delay - 0.1) / duration))
        let displayValue = m.valueRaw
        if (isFinite(m.num)) {
          const cur = m.num * pct
          displayValue = cur.toFixed(m.decimals)
        }
        const unitSize = Math.max(11, Math.round(Math.min(cardW * 0.11, cardH * 0.17)))
        let numSize = Math.max(22, Math.round(Math.min(cardW * 0.3, cardH * 0.36)))
        ctx.font = '800 ' + numSize + 'px ' + family
        const unitText = m.unit || ''
        ctx.font = '700 ' + unitSize + 'px ' + family
        const unitW = unitText ? ctx.measureText(unitText).width + unitSize * 0.2 : 0
        const maxNumW = cardW - pad * 2 - unitW
        ctx.font = '800 ' + numSize + 'px ' + family
        while (numSize > 16 && ctx.measureText(displayValue).width > maxNumW) {
          numSize -= 2
          ctx.font = '800 ' + numSize + 'px ' + family
        }
        const numBaseline = cy + cardH - pad - numSize * 0.42
        ctx.fillStyle = '#ffffff'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'alphabetic'
        ctx.fillText(displayValue, cx + pad, numBaseline)
        if (unitText) {
          const numW = ctx.measureText(displayValue).width
          ctx.font = '700 ' + unitSize + 'px ' + family
          ctx.fillStyle = hexA(accent, 0.95)
          ctx.fillText(unitText, cx + pad + numW + unitSize * 0.2, numBaseline)
        }
        const barW = (cardW - pad * 2) * pct
        ctx.fillStyle = hexA(accent, 0.5)
        ctx.beginPath()
        ctx.roundRect(cx + pad, cy + cardH - pad * 0.46, Math.max(2, barW), Math.max(2, S * 0.0035), S * 0.002)
        ctx.fill()
        ctx.restore()
      }
    }
    ctx.restore()
    function hexA(hex, a) {
      const s = String(hex || '#38bdf8').replace('#', '')
      const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
      const n = parseInt(full, 16)
      if (!isFinite(n) || full.length !== 6) return 'rgba(56,189,248,' + a + ')'
      return 'rgba(' + ((n >> 16) & 255) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + a + ')'
    }
  },
  dispose() {},
})
`},"builtin/line-chart":{manifest:Cd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#22c55e')
    const unit = String(p.unit ?? '')
    const duration = Math.max(0.2, Number(p.duration ?? 1.8))
    const showArea = p.area !== false
    const toNum = function (raw) {
      let s = ''
      const str = String(raw ?? '')
      for (let i = 0; i < str.length; i++) {
        const c = str[i]
        if ((c >= '0' && c <= '9') || c === '.' || c === '-') s += c
      }
      const n = Number(s)
      return isFinite(n) ? n : 0
    }
    const rows = []
    const lines = String(p.data ?? '').split('\\n')
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const sep = trimmed.indexOf('|')
      const label = sep >= 0 ? trimmed.slice(0, sep).trim() : ''
      const value = sep >= 0 ? toNum(trimmed.slice(sep + 1)) : toNum(trimmed)
      rows.push({ label: label, value: value })
      if (rows.length >= 12) break
    }
    if (rows.length === 0) return
    if (rows.length === 1) rows.push({ label: '', value: rows[0].value })
    let maxVal = 0
    for (const r of rows) maxVal = Math.max(maxVal, r.value)
    if (maxVal <= 0) maxVal = 1
    maxVal = maxVal * 1.12
    const title = String(p.title ?? '')
    const alphaIn = easeOut(clamp(time / 0.35))
    ctx.save()
    ctx.globalAlpha = alphaIn
    if (title) {
      const titleSize = Math.max(18, Math.round(H * 0.058))
      ctx.fillStyle = accent
      ctx.fillRect(W * 0.1, H * 0.135, Math.max(4, titleSize * 0.16), titleSize * 0.86)
      ctx.font = '700 ' + titleSize + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(title, W * 0.1 + titleSize * 0.45, H * 0.18)
    }
    const x0 = W * 0.11
    const x1 = W * 0.89
    const yTop = H * 0.31
    const yBot = H * 0.79
    ctx.lineWidth = Math.max(1, H * 0.0018)
    for (let g = 0; g <= 4; g++) {
      const gy = yTop + (yBot - yTop) * g / 4
      ctx.strokeStyle = g === 4 ? 'rgba(255,255,255,0.35)' : 'rgba(255,255,255,0.1)'
      ctx.beginPath()
      ctx.moveTo(x0, gy)
      ctx.lineTo(x1, gy)
      ctx.stroke()
    }
    const n = rows.length
    const pts = []
    for (let i = 0; i < n; i++) {
      pts.push({
        x: x0 + (x1 - x0) * (i / (n - 1)),
        y: yBot - (yBot - yTop) * (rows[i].value / maxVal)
      })
    }
    const prog = easeOut(clamp(time / duration))
    const drawn = prog * (n - 1)
    const segIndex = Math.min(n - 2, Math.floor(drawn))
    const segFrac = Math.min(1, drawn - segIndex)
    const partial = []
    for (let i = 0; i <= segIndex; i++) partial.push(pts[i])
    const a = pts[segIndex]
    const b = pts[Math.min(n - 1, segIndex + 1)]
    const tip = { x: a.x + (b.x - a.x) * segFrac, y: a.y + (b.y - a.y) * segFrac }
    if (prog > 0 && (partial.length === 0 || partial[partial.length - 1].x < tip.x || partial[partial.length - 1].y !== tip.y)) partial.push(tip)
    if (showArea && prog > 0.002) {
      ctx.beginPath()
      ctx.moveTo(partial[0].x, yBot)
      for (const pt of partial) ctx.lineTo(pt.x, pt.y)
      ctx.lineTo(tip.x, yBot)
      ctx.closePath()
      const grad = ctx.createLinearGradient(0, yTop, 0, yBot)
      grad.addColorStop(0, accent)
      grad.addColorStop(1, 'rgba(0,0,0,0)')
      ctx.save()
      ctx.globalAlpha = alphaIn * 0.35
      ctx.fillStyle = grad
      ctx.fill()
      ctx.restore()
    }
    if (prog > 0.002) {
      ctx.save()
      ctx.strokeStyle = accent
      ctx.lineWidth = Math.max(3, H * 0.007)
      ctx.lineJoin = 'round'
      ctx.lineCap = 'round'
      ctx.shadowColor = accent
      ctx.shadowBlur = H * 0.018
      ctx.beginPath()
      ctx.moveTo(partial[0].x, partial[0].y)
      for (let i = 1; i < partial.length; i++) ctx.lineTo(partial[i].x, partial[i].y)
      ctx.stroke()
      ctx.restore()
    }
    const labelSize = Math.max(11, Math.round(H * 0.032))
    const valueSize = Math.max(12, Math.round(H * 0.038))
    for (let i = 0; i < n; i++) {
      const pt = pts[i]
      const reached = drawn >= i - 0.001
      if (reached) {
        ctx.fillStyle = '#ffffff'
        ctx.strokeStyle = accent
        ctx.lineWidth = Math.max(2, H * 0.004)
        ctx.beginPath()
        ctx.arc(pt.x, pt.y, Math.max(4, H * 0.013), 0, Math.PI * 2)
        ctx.fill()
        ctx.stroke()
        const pTarget = i / (n - 1)
        const tReach = duration * (1 - Math.pow(1 - pTarget, 1 / 3))
        const vAlpha = easeOut(clamp((time - tReach) / 0.3))
        ctx.save()
        ctx.globalAlpha = alphaIn * vAlpha
        ctx.font = '700 ' + valueSize + 'px ' + family
        ctx.fillStyle = '#ffffff'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'bottom'
        const valText = (Number.isInteger(rows[i].value) ? String(rows[i].value) : rows[i].value.toFixed(1)) + unit
        ctx.fillText(valText, pt.x, pt.y - valueSize * 0.55)
        ctx.restore()
      }
      if (rows[i].label) {
        let ls = labelSize
        ctx.font = '500 ' + ls + 'px ' + family
        const slotW = (x1 - x0) / Math.max(1, n - 1)
        while (ls > 9 && ctx.measureText(rows[i].label).width > slotW * 0.92) {
          ls = Math.round(ls * 0.92)
          ctx.font = '500 ' + ls + 'px ' + family
        }
        ctx.fillStyle = 'rgba(255,255,255,0.72)'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'top'
        ctx.fillText(rows[i].label, pt.x, yBot + H * 0.02)
      }
    }
    if (prog > 0.02 && prog < 1) {
      const pulse = 1 + 0.5 * Math.sin(time * 10)
      ctx.fillStyle = accent
      ctx.globalAlpha = alphaIn * 0.35 * (1 - prog * 0.5)
      ctx.beginPath()
      ctx.arc(tip.x, tip.y, Math.max(5, H * 0.016) * (1 + 0.25 * pulse), 0, Math.PI * 2)
      ctx.fill()
      ctx.globalAlpha = alphaIn
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/logo-reveal-3d":{manifest:lf,code:`
(function () {
  function roundedShape(T, w, h, r) {
    const s = new T.Shape()
    const x = -w / 2, y = -h / 2
    const rr = Math.min(r, w / 2, h / 2)
    s.moveTo(x + rr, y)
    s.lineTo(x + w - rr, y)
    s.quadraticCurveTo(x + w, y, x + w, y + rr)
    s.lineTo(x + w, y + h - rr)
    s.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    s.lineTo(x + rr, y + h)
    s.quadraticCurveTo(x, y + h, x, y + h - rr)
    s.lineTo(x, y + rr)
    s.quadraticCurveTo(x, y, x + rr, y)
    return s
  }
  function roundRectPath(ctx, x, y, w, h, r) {
    const rr = Math.min(r, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + rr, y)
    ctx.lineTo(x + w - rr, y)
    ctx.quadraticCurveTo(x + w, y, x + w, y + rr)
    ctx.lineTo(x + w, y + h - rr)
    ctx.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    ctx.lineTo(x + rr, y + h)
    ctx.quadraticCurveTo(x, y + h, x, y + h - rr)
    ctx.lineTo(x, y + rr)
    ctx.quadraticCurveTo(x, y, x + rr, y)
    ctx.closePath()
  }
  function logoTexture(T, bitmap, name, tagline, accent, family) {
    const cw = 1024
    const ch = 512
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    ctx.clearRect(0, 0, cw, ch)
    if (bitmap) {
      const maxW = 840
      const maxH = 320
      const fit = Math.min(maxW / bitmap.width, maxH / bitmap.height)
      const dw = bitmap.width * fit
      const dh = bitmap.height * fit
      ctx.drawImage(bitmap, (cw - dw) / 2, 62 + (maxH - dh) / 2, dw, dh)
    } else {
      let size = 220
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.font = '800 ' + size + 'px ' + family
      while (size > 40 && ctx.measureText(name).width > 860) {
        size = Math.round(size * 0.92)
        ctx.font = '800 ' + size + 'px ' + family
      }
      ctx.shadowColor = accent
      ctx.shadowBlur = size * 0.25
      ctx.fillStyle = '#ffffff'
      ctx.fillText(name, cw / 2, 205)
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
    }
    const barW = 120
    const barH = 8
    roundRectPath(ctx, cw / 2 - barW / 2, 396, barW, barH, barH / 2)
    ctx.fillStyle = accent
    ctx.fill()
    if (tagline) {
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.font = '600 40px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.8)'
      ctx.fillText(tagline, cw / 2, 450)
    }
    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    texture.needsUpdate = true
    return texture
  }
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.width = host.width
      this.height = host.height
      this.params = params
      const family = host.fontFamily
      if (!family) throw new Error('project font is not loaded for this motion component')
      const accent = String(params.accent ?? '#38bdf8')
      const name = String(params.name ?? '')
      const tagline = String(params.tagline ?? '').trim()
      let logoBitmap = null
      if (params.logo && typeof host.loadImage === 'function') {
        try { logoBitmap = await host.loadImage(String(params.logo)) } catch (_) { logoBitmap = null }
      }
      const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
      renderer.setPixelRatio(1)
      renderer.setSize(host.width, host.height, false)
      renderer.setClearColor(0x000000, 0)
      this.renderer = renderer
      const scene = new T.Scene()
      const aspect = host.width / host.height
      const camera = new T.PerspectiveCamera(36, aspect, 0.1, 100)
      camera.position.set(0, 0, Math.max(3.3, 4.4 / Math.max(0.25, aspect)))
      this.scene = scene
      this.camera = camera
      const group = new T.Group()
      scene.add(group)
      this.group = group
      this.disposables = []
      const plaqueGeo = new T.ExtrudeGeometry(roundedShape(T, 2.62, 1.36, 0.16), {
        depth: 0.08,
        bevelEnabled: true,
        bevelThickness: 0.03,
        bevelSize: 0.03,
        bevelSegments: 2,
        curveSegments: 12,
        steps: 1,
      })
      plaqueGeo.translate(0, 0, -0.04)
      const plaqueMat = new T.MeshStandardMaterial({
        color: new T.Color(0x0b1220),
        roughness: 0.2,
        metalness: 0.45,
        transparent: true,
        opacity: 0.72,
      })
      const plaque = new T.Mesh(plaqueGeo, plaqueMat)
      group.add(plaque)
      this.disposables.push(plaqueGeo, plaqueMat)
      this.plaqueMat = plaqueMat
      const texture = logoTexture(T, logoBitmap, name, tagline, accent, family)
      if (logoBitmap && typeof logoBitmap.close === 'function') logoBitmap.close()
      const logoGeo = new T.PlaneGeometry(2.34, 1.17)
      const logoMat = new T.MeshBasicMaterial({ map: texture, transparent: true, depthWrite: false, toneMapped: false })
      const logo = new T.Mesh(logoGeo, logoMat)
      logo.position.z = 0.08
      logo.renderOrder = 2
      group.add(logo)
      this.disposables.push(texture, logoGeo, logoMat)
      this.logoMat = logoMat
      const ringGeo = new T.TorusGeometry(1.5, 0.018, 12, 96)
      const ringMat = new T.MeshBasicMaterial({ color: new T.Color(accent), transparent: true, opacity: 0.62 })
      const ring = new T.Mesh(ringGeo, ringMat)
      ring.position.z = -0.06
      group.add(ring)
      this.ring = ring
      this.ringMat = ringMat
      this.disposables.push(ringGeo, ringMat)
      const ringGeo2 = new T.TorusGeometry(1.68, 0.01, 10, 96)
      const ringMat2 = new T.MeshBasicMaterial({ color: new T.Color(accent), transparent: true, opacity: 0.25 })
      const ring2 = new T.Mesh(ringGeo2, ringMat2)
      ring2.position.z = -0.07
      group.add(ring2)
      this.ring2 = ring2
      this.ringMat2 = ringMat2
      this.disposables.push(ringGeo2, ringMat2)
      const key = new T.DirectionalLight(0xffffff, 2.2)
      key.position.set(3, 4, 5)
      scene.add(key)
      const rim = new T.PointLight(new T.Color(accent), 14, 14)
      rim.position.set(-3, 2, 4)
      scene.add(rim)
      scene.add(new T.AmbientLight(0xffffff, 0.8))
    },
    renderFrame(time) {
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
      const back = function (t) {
        if (t <= 0) return 0
        if (t >= 1) return 1
        const c1 = 1.70158
        const c3 = c1 + 1
        return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
      }
      const p = this.params
      const dur = Math.max(0.2, Number(p.duration ?? 1.2))
      const speed = Math.max(0, Number(p.spin ?? 0.35))
      const enter = clamp(time / dur)
      const eased = easeOut(enter)
      const scale = 0.72 + 0.28 * back(enter)
      this.group.scale.setScalar(scale)
      this.group.rotation.y = (1 - eased) * -0.7 + Math.sin(time * speed) * 0.22
      this.group.rotation.x = Math.sin(time * speed * 0.8) * 0.08
      this.group.position.y = Math.sin(time * speed * 1.1) * 0.05
      this.ring.rotation.z = time * speed * 0.9
      this.ring2.rotation.z = -time * speed * 0.6
      const a = easeOut(clamp(time / 0.4))
      this.plaqueMat.opacity = 0.72 * a
      this.logoMat.opacity = a
      this.ringMat.opacity = 0.62 * a
      this.ringMat2.opacity = 0.25 * a
      this.renderer.render(this.scene, this.camera)
    },
    dispose() {
      for (const item of this.disposables ?? []) {
        if (item && typeof item.dispose === 'function') item.dispose()
      }
      this.disposables = []
      this.renderer?.dispose?.()
      this.renderer = null
    },
  })
})()
`},"builtin/lower-third":{manifest:md,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#3b82f6')
    const name = String(p.name ?? '')
    const role = String(p.role ?? '')
    const panelW = clamp(Number(p.width ?? 0.46)) * W
    const panelH = Math.max(H * 0.13, Math.min(H * 0.17, panelW * 0.24))
    const margin = W * 0.06
    const pos = String(p.position ?? 'left')
    const finalX = pos === 'center' ? (W - panelW) / 2 : pos === 'right' ? W - margin - panelW : margin
    const finalY = H * 0.9 - panelH
    const radius = panelH * 0.16
    const pad = panelH * 0.22
    const barW = Math.max(6, panelW * 0.018)
    const pBar = easeOut(clamp(time / 0.35))
    const pPanel = easeOut(clamp((time - 0.12) / 0.5))
    const pName = easeOut(clamp((time - 0.28) / 0.45))
    const pRole = easeOut(clamp((time - 0.4) / 0.45))
    const offsetX = -(1 - pPanel) * W * 0.1
    ctx.save()
    ctx.translate(offsetX, 0)
    ctx.globalAlpha = pPanel
    ctx.shadowColor = 'rgba(0,0,0,0.35)'
    ctx.shadowBlur = panelH * 0.25
    ctx.shadowOffsetY = panelH * 0.06
    ctx.beginPath()
    const x0 = finalX, y0 = finalY
    ctx.moveTo(x0 + radius, y0)
    ctx.lineTo(x0 + panelW - radius, y0)
    ctx.quadraticCurveTo(x0 + panelW, y0, x0 + panelW, y0 + radius)
    ctx.lineTo(x0 + panelW, y0 + panelH - radius)
    ctx.quadraticCurveTo(x0 + panelW, y0 + panelH, x0 + panelW - radius, y0 + panelH)
    ctx.lineTo(x0 + radius, y0 + panelH)
    ctx.quadraticCurveTo(x0, y0 + panelH, x0, y0 + panelH - radius)
    ctx.lineTo(x0, y0 + radius)
    ctx.quadraticCurveTo(x0, y0, x0 + radius, y0)
    ctx.closePath()
    ctx.fillStyle = 'rgba(15, 23, 42, 0.82)'
    ctx.fill()
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.shadowOffsetY = 0
    ctx.lineWidth = Math.max(1, panelH * 0.012)
    ctx.strokeStyle = 'rgba(255,255,255,0.18)'
    ctx.stroke()
    const barH = (panelH - pad * 2) * pBar
    const barX = finalX + pad + barW / 2
    const barY = finalY + panelH / 2
    ctx.fillStyle = accent
    ctx.beginPath()
    ctx.roundRect(barX - barW / 2, barY - barH / 2, barW, barH, barW / 2)
    ctx.fill()
    const textX = finalX + pad + barW + pad * 0.9
    const maxTextW = finalX + panelW - pad - textX
    let nameSize = panelH * 0.34
    ctx.font = '700 ' + Math.round(nameSize) + 'px ' + family
    while (name.length > 1 && ctx.measureText(name).width > maxTextW && nameSize > 12) {
      nameSize = nameSize * 0.94
      ctx.font = '700 ' + Math.round(nameSize) + 'px ' + family
    }
    let roleSize = panelH * 0.23
    ctx.font = Math.round(roleSize) + 'px ' + family
    while (role.length > 1 && ctx.measureText(role).width > maxTextW && roleSize > 10) {
      roleSize = roleSize * 0.94
      ctx.font = Math.round(roleSize) + 'px ' + family
    }
    ctx.textAlign = 'left'
    ctx.textBaseline = 'alphabetic'
    const nameY = finalY + panelH * 0.47
    const roleY = finalY + panelH * 0.78
    ctx.globalAlpha = pPanel * pName
    ctx.fillStyle = '#ffffff'
    ctx.font = '700 ' + Math.round(nameSize) + 'px ' + family
    ctx.fillText(name, textX, nameY + (1 - pName) * panelH * 0.1)
    ctx.globalAlpha = pPanel * pRole * 0.78
    ctx.fillStyle = '#e2e8f0'
    ctx.font = Math.round(roleSize) + 'px ' + family
    ctx.fillText(role, textX, roleY + (1 - pRole) * panelH * 0.08)
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/neon-flicker-title":{manifest:of,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#22d3ee')
    const headline = String(p.headline ?? '').trim()
    if (!headline) return
    const subline = String(p.subline ?? '').trim()
    const useFlicker = p.flicker !== false
    const useGlitch = p.glitch !== false
    const enter = easeOut(clamp(time / 0.5))
    let alpha = enter
    if (useFlicker && time > 0.5) {
      const dip = Math.sin(time * 27.3) * Math.sin(time * 11.7)
      if (dip > 0.86) alpha *= 0.55
      else alpha *= 0.9 + 0.1 * Math.sin(time * 39.1)
    }
    let size = Math.max(26, Math.round(H * 0.14))
    ctx.font = '900 ' + size + 'px ' + family
    while (size > 20 && ctx.measureText(headline).width > W * 0.86) {
      size = Math.round(size * 0.94)
      ctx.font = '900 ' + size + 'px ' + family
    }
    const cy = subline ? H * 0.44 : H * 0.5
    ctx.save()
    ctx.globalAlpha = alpha
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    const scale = 0.92 + 0.08 * enter
    ctx.translate(W / 2, cy)
    ctx.scale(scale, scale)
    const glitchOn = useGlitch && Math.sin(time * 19.7) * Math.sin(time * 7.3) > 0.72
    const jitter = glitchOn ? size * 0.035 : size * 0.008
    ctx.save()
    ctx.globalAlpha = alpha * 0.55
    ctx.fillStyle = '#f0abfc'
    ctx.fillText(headline, -jitter, size * 0.02)
    ctx.fillStyle = '#67e8f9'
    ctx.fillText(headline, jitter, -size * 0.02)
    ctx.restore()
    ctx.shadowColor = accent
    ctx.shadowBlur = size * 0.38
    ctx.fillStyle = accent
    ctx.fillText(headline, 0, 0)
    ctx.shadowBlur = size * 0.16
    ctx.fillStyle = '#ffffff'
    ctx.fillText(headline, 0, 0)
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    const barProg = easeOut(clamp((time - 0.45) / 0.6))
    const barW = Math.min(W * 0.32, size * 4.5) * barProg
    const barH = Math.max(3, size * 0.055)
    if (barW > 1) {
      ctx.shadowColor = accent
      ctx.shadowBlur = barH * 3
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(-barW / 2, size * 0.78, barW, barH, barH / 2)
      ctx.fill()
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
    }
    ctx.restore()
    if (subline) {
      const sp = easeOut(clamp((time - 0.7) / 0.6))
      if (sp > 0) {
        ctx.save()
        ctx.globalAlpha = alpha * sp
        const ss = Math.max(14, Math.round(H * 0.045))
        ctx.font = '600 ' + ss + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.85)'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(subline, W / 2, cy + size * 1.15)
        ctx.restore()
      }
    }
  },
  dispose() {},
})
`},"builtin/particle-burst":{manifest:ep,code:ip},"builtin/particle-galaxy":{manifest:Tf,code:np},"builtin/particle-morph":{manifest:Ef,code:rp},"builtin/particle-text":{manifest:tp,code:ap},"builtin/photo-card-3d":{manifest:uf,code:`
(function () {
  function roundedShape(T, w, h, r) {
    const s = new T.Shape()
    const x = -w / 2, y = -h / 2
    const rr = Math.min(r, w / 2, h / 2)
    s.moveTo(x + rr, y)
    s.lineTo(x + w - rr, y)
    s.quadraticCurveTo(x + w, y, x + w, y + rr)
    s.lineTo(x + w, y + h - rr)
    s.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    s.lineTo(x + rr, y + h)
    s.quadraticCurveTo(x, y + h, x, y + h - rr)
    s.lineTo(x, y + rr)
    s.quadraticCurveTo(x, y, x + rr, y)
    return s
  }
  function roundRectPath(ctx, x, y, w, h, r) {
    const rr = Math.min(r, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + rr, y)
    ctx.lineTo(x + w - rr, y)
    ctx.quadraticCurveTo(x + w, y, x + w, y + rr)
    ctx.lineTo(x + w, y + h - rr)
    ctx.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    ctx.lineTo(x + rr, y + h)
    ctx.quadraticCurveTo(x, y + h, x, y + h - rr)
    ctx.lineTo(x, y + rr)
    ctx.quadraticCurveTo(x, y, x + rr, y)
    ctx.closePath()
  }
  function photoTexture(T, bitmap, caption, accent, family) {
    const cw = 900
    const ch = 1120
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    ctx.clearRect(0, 0, cw, ch)
    roundRectPath(ctx, 0, 0, cw, ch, 52)
    ctx.fillStyle = '#f8fafc'
    ctx.fill()
    const px = 54
    const py = 54
    const pw = 792
    const ph = 792
    ctx.save()
    roundRectPath(ctx, px, py, pw, ph, 28)
    ctx.clip()
    if (bitmap) {
      const fit = Math.max(pw / bitmap.width, ph / bitmap.height)
      const dw = bitmap.width * fit
      const dh = bitmap.height * fit
      ctx.drawImage(bitmap, px + (pw - dw) / 2, py + (ph - dh) / 2, dw, dh)
    } else {
      const g = ctx.createLinearGradient(px, py, px + pw, py + ph)
      g.addColorStop(0, '#1e293b')
      g.addColorStop(1, accent)
      ctx.fillStyle = g
      ctx.fillRect(px, py, pw, ph)
      ctx.fillStyle = 'rgba(255,255,255,0.88)'
      ctx.font = '700 64px ' + family
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText('PHOTO', px + pw / 2, py + ph / 2)
    }
    ctx.restore()
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    let capSize = 54
    ctx.font = '700 ' + capSize + 'px ' + family
    while (capSize > 24 && ctx.measureText(caption).width > pw - 40) {
      capSize = Math.round(capSize * 0.92)
      ctx.font = '700 ' + capSize + 'px ' + family
    }
    ctx.fillStyle = '#0f172a'
    ctx.fillText(caption, cw / 2, 906)
    roundRectPath(ctx, cw / 2 - 54, 966, 108, 8, 4)
    ctx.fillStyle = accent
    ctx.fill()
    ctx.font = '600 30px ' + family
    ctx.fillStyle = 'rgba(15,23,42,0.5)'
    ctx.fillText('CAPTURED MOMENT', cw / 2, 1030)
    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    texture.needsUpdate = true
    return texture
  }
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.width = host.width
      this.height = host.height
      this.params = params
      const family = host.fontFamily
      if (!family) throw new Error('project font is not loaded for this motion component')
      const accent = String(params.accent ?? '#f59e0b')
      this.host = host
      this.videoRef = String(params.video ?? '').trim()
      let bitmap = null
      if (params.image && typeof host.loadImage === 'function') {
        try { bitmap = await host.loadImage(String(params.image)) } catch (_) { bitmap = null }
      }
      const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
      renderer.setPixelRatio(1)
      renderer.setSize(host.width, host.height, false)
      renderer.setClearColor(0x000000, 0)
      this.renderer = renderer
      const scene = new T.Scene()
      const aspect = host.width / host.height
      const camera = new T.PerspectiveCamera(38, aspect, 0.1, 100)
      camera.position.set(0, 0, Math.max(3.2, 3.8 / Math.max(0.25, aspect)))
      this.scene = scene
      this.camera = camera
      const group = new T.Group()
      scene.add(group)
      this.group = group
      this.disposables = []
      const W = 1.62
      const H = 2.0
      const bodyGeo = new T.ExtrudeGeometry(roundedShape(T, W, H, 0.14), {
        depth: 0.06,
        bevelEnabled: true,
        bevelThickness: 0.02,
        bevelSize: 0.02,
        bevelSegments: 2,
        curveSegments: 12,
        steps: 1,
      })
      bodyGeo.translate(0, 0, -0.03)
      const bodyMat = new T.MeshStandardMaterial({ color: new T.Color(0xf1f5f9), roughness: 0.35, metalness: 0.05 })
      const body = new T.Mesh(bodyGeo, bodyMat)
      group.add(body)
      this.disposables.push(bodyGeo, bodyMat)
      const texture = photoTexture(T, bitmap, String(params.caption ?? ''), accent, family)
      if (bitmap && typeof bitmap.close === 'function') bitmap.close()
      const faceGeo = new T.PlaneGeometry(W, H)
      const faceMat = new T.MeshBasicMaterial({ map: texture, transparent: true, depthWrite: false, toneMapped: false })
      const face = new T.Mesh(faceGeo, faceMat)
      face.position.z = 0.055
      face.renderOrder = 2
      group.add(face)
      this.disposables.push(texture, faceGeo, faceMat)
      this.faceMat = faceMat
      const shadowGeo = new T.PlaneGeometry(W * 1.12, H * 1.12)
      const shadowMat = new T.MeshBasicMaterial({ color: new T.Color(0x000000), transparent: true, opacity: 0.32, depthWrite: false })
      const shadow = new T.Mesh(shadowGeo, shadowMat)
      shadow.position.z = -0.09
      group.add(shadow)
      this.disposables.push(shadowGeo, shadowMat)
      const key = new T.DirectionalLight(0xffffff, 2.1)
      key.position.set(3, 4, 5)
      scene.add(key)
      scene.add(new T.AmbientLight(0xffffff, 0.85))
    },
    renderFrame(time) {
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
      const back = function (t) {
        if (t <= 0) return 0
        if (t >= 1) return 1
        const c1 = 1.70158
        const c3 = c1 + 1
        return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
      }
      const p = this.params
      const motion = String(p.motion ?? 'float')
      const dur = Math.max(0.2, Number(p.duration ?? 1))
      const enter = clamp(time / dur)
      let scale = 0.72 + 0.28 * back(enter)
      if (motion === 'float') {
        this.group.rotation.y = Math.sin(time * 0.9) * 0.32
        this.group.rotation.x = Math.sin(time * 0.7) * 0.12
        this.group.position.y = Math.sin(time * 0.8) * 0.06
      } else if (motion === 'swing') {
        this.group.rotation.y = Math.sin(time * 1.1) * 0.82
        this.group.rotation.z = Math.sin(time * 1.1) * 0.06
        this.group.position.y = Math.sin(time * 1.1) * 0.03
      } else {
        const flipEase = easeOut(clamp(time / Math.max(0.3, dur)))
        this.group.rotation.y = (1 - flipEase) * Math.PI * 0.9 + Math.sin(time * 0.9) * 0.16
        this.group.rotation.x = Math.sin(time * 0.7) * 0.06
        this.group.position.y = Math.sin(time * 0.8) * 0.04
        scale = 0.82 + 0.18 * flipEase
      }
      this.group.scale.setScalar(scale)
      this.faceMat.opacity = easeOut(clamp(time / 0.3))
      this.renderer.render(this.scene, this.camera)
    },
    dispose() {
      for (const item of this.disposables ?? []) {
        if (item && typeof item.dispose === 'function') item.dispose()
      }
      this.disposables = []
      this.renderer?.dispose?.()
      this.renderer = null
    },
  })
})()
`},"builtin/photo-wall":{manifest:hf,code:`
(function () {
  function roundRectPath(ctx, x, y, w, h, r) {
    const rr = Math.min(r, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + rr, y)
    ctx.lineTo(x + w - rr, y)
    ctx.quadraticCurveTo(x + w, y, x + w, y + rr)
    ctx.lineTo(x + w, y + h - rr)
    ctx.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    ctx.lineTo(x + rr, y + h)
    ctx.quadraticCurveTo(x, y + h, x, y + h - rr)
    ctx.lineTo(x, y + rr)
    ctx.quadraticCurveTo(x, y, x + rr, y)
    ctx.closePath()
  }
  function cardTexture(T, bitmap, caption, accent, family) {
    const cw = 600
    const ch = 750
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    ctx.clearRect(0, 0, cw, ch)
    roundRectPath(ctx, 0, 0, cw, ch, 34)
    ctx.fillStyle = '#f8fafc'
    ctx.fill()
    const px = 34, py = 34, pw = cw - 68, ph = 560
    ctx.save()
    roundRectPath(ctx, px, py, pw, ph, 20)
    ctx.clip()
    if (bitmap) {
      const fit = Math.max(pw / bitmap.width, ph / bitmap.height)
      const dw = bitmap.width * fit
      const dh = bitmap.height * fit
      ctx.drawImage(bitmap, px + (pw - dw) / 2, py + (ph - dh) / 2, dw, dh)
    } else {
      const g = ctx.createLinearGradient(px, py, px + pw, py + ph)
      g.addColorStop(0, '#1e293b')
      g.addColorStop(1, accent)
      ctx.fillStyle = g
      ctx.fillRect(px, py, pw, ph)
      ctx.fillStyle = 'rgba(255,255,255,0.85)'
      ctx.font = '700 56px ' + family
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText('PHOTO', cw / 2, py + ph / 2)
    }
    ctx.restore()
    if (caption) {
      let size = 44
      ctx.font = '700 ' + size + 'px ' + family
      while (size > 22 && ctx.measureText(caption).width > pw) {
        size = Math.round(size * 0.92)
        ctx.font = '700 ' + size + 'px ' + family
      }
      ctx.fillStyle = '#0f172a'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(caption, cw / 2, 650)
    }
    roundRectPath(ctx, cw / 2 - 44, 700, 88, 7, 3)
    ctx.fillStyle = accent
    ctx.fill()
    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    texture.needsUpdate = true
    return texture
  }
  function titleTexture(T, text, family) {
    const cw = 1024, ch = 140
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    ctx.clearRect(0, 0, cw, ch)
    let size = 76
    ctx.font = '800 ' + size + 'px ' + family
    while (size > 28 && ctx.measureText(text).width > cw - 40) {
      size = Math.round(size * 0.92)
      ctx.font = '800 ' + size + 'px ' + family
    }
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillStyle = '#ffffff'
    ctx.shadowColor = 'rgba(0,0,0,0.5)'
    ctx.shadowBlur = 18
    ctx.fillText(text, cw / 2, ch / 2)
    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    texture.needsUpdate = true
    return texture
  }
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.width = host.width
      this.height = host.height
      this.params = params
      const family = host.fontFamily
      if (!family) throw new Error('project font is not loaded for this motion component')
      const accent = String(params.accent ?? '#38bdf8')
      const entries = []
      const lines = String(params.images ?? '').split(String.fromCharCode(10))
      for (const line of lines) {
        const trimmed = line.trim()
        if (!trimmed) continue
        const sep = trimmed.indexOf('|')
        entries.push({ ref: sep >= 0 ? trimmed.slice(0, sep).trim() : trimmed, caption: sep >= 0 ? trimmed.slice(sep + 1).trim() : '' })
        if (entries.length >= 6) break
      }
      const loaded = []
      for (const entry of entries) {
        let bmp = null
        if (entry.ref && typeof host.loadImage === 'function') {
          try { bmp = await host.loadImage(entry.ref) } catch (_) { bmp = null }
        }
        loaded.push({ bitmap: bmp, caption: entry.caption })
      }
      const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
      renderer.setPixelRatio(1)
      renderer.setSize(host.width, host.height, false)
      renderer.setClearColor(0x000000, 0)
      this.renderer = renderer
      const scene = new T.Scene()
      const aspect = host.width / host.height
      const n = Math.max(1, loaded.length)
      const gap = Math.max(0.8, Number(params.gap ?? 1.45))
      const cardW = 1.15
      const cardH = 1.44
      const span = Math.max(cardW, (n - 1) * gap + cardW)
      const camera = new T.PerspectiveCamera(38, aspect, 0.1, 100)
      const needZ = Math.max(3.4, (span * 0.6) / (Math.tan(19 * Math.PI / 180) * Math.max(0.25, aspect)), (cardH * 0.6 + 0.95) / Math.tan(19 * Math.PI / 180))
      camera.position.set(0, 0, needZ)
      this.scene = scene
      this.camera = camera
      const group = new T.Group()
      scene.add(group)
      this.group = group
      this.disposables = []
      this.cards = []
      if (loaded.length === 0) {
        const tex = cardTexture(T, null, '', accent, family)
        const geo = new T.PlaneGeometry(cardW, cardH)
        const mat = new T.MeshBasicMaterial({ map: tex, transparent: true, toneMapped: false })
        const mesh = new T.Mesh(geo, mat)
        group.add(mesh)
        this.cards.push({ mesh: mesh, mat: mat, baseY: 0, baseZ: 0, baseRot: 0 })
        this.disposables.push(tex, geo, mat)
      } else {
        for (let i = 0; i < loaded.length; i++) {
          const entry = loaded[i]
          const tex = cardTexture(T, entry.bitmap, entry.caption, accent, family)
          if (entry.bitmap && typeof entry.bitmap.close === 'function') entry.bitmap.close()
          const geo = new T.PlaneGeometry(cardW, cardH)
          const mat = new T.MeshBasicMaterial({ map: tex, transparent: true, depthWrite: false, toneMapped: false })
          const mesh = new T.Mesh(geo, mat)
          const bx = (i - (loaded.length - 1) / 2) * gap
          const by = (i % 2 === 0 ? 0.12 : -0.1)
          const bz = (i % 2 === 0 ? 0.1 : -0.22)
          mesh.position.set(bx, by, bz)
          mesh.rotation.y = (i - (loaded.length - 1) / 2) * -0.08
          mesh.rotation.z = (i % 2 === 0 ? -0.025 : 0.025)
          group.add(mesh)
          this.cards.push({ mesh: mesh, mat: mat, baseY: by, baseZ: bz, baseRot: mesh.rotation.y, phase: i * 0.9 })
          this.disposables.push(tex, geo, mat)
        }
      }
      const title = String(params.title ?? '').trim()
      if (title) {
        const ttex = titleTexture(T, title, family)
        const tgeo = new T.PlaneGeometry(2.6, 0.355)
        const tmat = new T.MeshBasicMaterial({ map: ttex, transparent: true, depthWrite: false, toneMapped: false })
        const tmesh = new T.Mesh(tgeo, tmat)
        tmesh.position.set(0, cardH * 0.5 + 0.55, 0.1)
        group.add(tmesh)
        this.disposables.push(ttex, tgeo, tmat)
        this.titleMat = tmat
      }
      scene.add(new T.AmbientLight(0xffffff, 1))
    },
    renderFrame(time) {
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
      const back = function (t) {
        if (t <= 0) return 0
        if (t >= 1) return 1
        const c1 = 1.70158
        const c3 = c1 + 1
        return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
      }
      const p = this.params
      const mode = String(p.motion ?? 'orbit')
      const dur = Math.max(0.2, Number(p.duration ?? 1.2))
      const enter = clamp(time / dur)
      const eased = easeOut(enter)
      this.group.scale.setScalar(0.84 + 0.16 * back(enter))
      if (mode === 'orbit') {
        this.group.rotation.y = Math.sin(time * 0.55) * 0.34
        this.group.rotation.x = Math.sin(time * 0.4) * 0.05
        this.group.position.x = Math.sin(time * 0.35) * 0.25
      } else if (mode === 'pan') {
        this.group.rotation.y = Math.sin(time * 0.45) * 0.12
        this.group.position.x = Math.sin(time * 0.7) * 0.55
      } else {
        this.group.rotation.y = Math.sin(time * 0.6) * 0.18
        this.group.rotation.x = Math.sin(time * 0.5) * 0.06
        this.group.position.y = Math.sin(time * 0.8) * 0.06
      }
      const a = easeOut(clamp(time / 0.35))
      for (const c of this.cards) {
        c.mat.opacity = a
        if (mode === 'float') {
          c.mesh.position.y = c.baseY + Math.sin(time * 1.1 + c.phase) * 0.05
          c.mesh.rotation.y = c.baseRot + Math.sin(time * 0.7 + c.phase) * 0.06
        }
      }
      if (this.titleMat) this.titleMat.opacity = a
      this.globalAlpha = eased
      this.renderer.render(this.scene, this.camera)
    },
    dispose() {
      for (const item of this.disposables ?? []) {
        if (item && typeof item.dispose === 'function') item.dispose()
      }
      this.disposables = []
      this.cards = []
      this.renderer?.dispose?.()
      this.renderer = null
    },
  })
})()
`},"builtin/previz-shot":{manifest:gf,code:`
(function () {
  function hexNumber(hex) {
    const s = String(hex || '#94a3b8').replace('#', '')
    const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
    const n = parseInt(full, 16)
    return isFinite(n) && full.length === 6 ? n : 0x94a3b8
  }
  function parseJSON(value, fallback) {
    try {
      if (typeof value === 'string') {
        const trimmed = value.trim()
        if (!trimmed) return fallback
        return JSON.parse(trimmed)
      }
      if (value && typeof value === 'object') return value
    } catch (_) {}
    return fallback
  }
  function sampleAnim(anim, time, fallback) {
    if (!Array.isArray(anim) || anim.length === 0) return fallback
    const pts = anim.filter(function (p) { return Array.isArray(p) && p.length >= 4 })
    if (pts.length === 0) return fallback
    if (time <= Number(pts[0][0])) return [Number(pts[0][1]), Number(pts[0][2]), Number(pts[0][3])]
    const last = pts[pts.length - 1]
    if (time >= Number(last[0])) return [Number(last[1]), Number(last[2]), Number(last[3])]
    for (let i = 0; i < pts.length - 1; i++) {
      const a = pts[i]
      const b = pts[i + 1]
      if (time >= Number(a[0]) && time <= Number(b[0])) {
        const span = Number(b[0]) - Number(a[0])
        const k = span > 0 ? (time - Number(a[0])) / span : 1
        return [Number(a[1]) + (Number(b[1]) - Number(a[1])) * k, Number(a[2]) + (Number(b[2]) - Number(a[2])) * k, Number(a[3]) + (Number(b[3]) - Number(a[3])) * k]
      }
    }
    return [Number(last[1]), Number(last[2]), Number(last[3])]
  }
  function sampleCamera(keys, time) {
    const list = (Array.isArray(keys) ? keys : []).filter(function (k) { return k && Array.isArray(k.pos) && k.pos.length >= 3 }).slice().sort(function (a, b) { return Number(a.t || 0) - Number(b.t || 0) })
    if (list.length === 0) return { pos: [0, 2.3, 6.8], look: [0, 0.9, 0], fov: 40 }
    function read(k) {
      const pos = k.pos.map(Number)
      const look = Array.isArray(k.look) && k.look.length >= 3 ? k.look.map(Number) : [0, 0.9, 0]
      const fov = Math.max(12, Math.min(100, Number(k.fov ?? 40)))
      return { pos: pos, look: look, fov: fov }
    }
    const first = read(list[0])
    if (time <= Number(list[0].t || 0)) return first
    const last = read(list[list.length - 1])
    if (time >= Number(list[list.length - 1].t || 0)) return last
    for (let i = 0; i < list.length - 1; i++) {
      const t0 = Number(list[i].t || 0)
      const t1 = Number(list[i + 1].t || 0)
      if (time >= t0 && time <= t1) {
        const a = read(list[i])
        const b = read(list[i + 1])
        const k = t1 > t0 ? (time - t0) / (t1 - t0) : 1
        return {
          pos: [a.pos[0] + (b.pos[0] - a.pos[0]) * k, a.pos[1] + (b.pos[1] - a.pos[1]) * k, a.pos[2] + (b.pos[2] - a.pos[2]) * k],
          look: [a.look[0] + (b.look[0] - a.look[0]) * k, a.look[1] + (b.look[1] - a.look[1]) * k, a.look[2] + (b.look[2] - a.look[2]) * k],
          fov: a.fov + (b.fov - a.fov) * k,
        }
      }
    }
    return last
  }
  function animateActorRig(rig, spec, time) {
    const action = String(spec.action || (Array.isArray(spec.anim) && spec.anim.length >= 2 ? 'walk' : 'stand')).toLowerCase()
    const t = time + (Number(spec.phase ?? 0) || 0)
    const ua = rig.upperArmL, ub = rig.upperArmR, fa = rig.forearmL, fb = rig.forearmR
    const hl = rig.hipL, hr = rig.hipR, sl = rig.shinL, sr = rig.shinR
    const pelvis = rig.pelvis, chest = rig.chest, headG = rig.head
    pelvis.position.y = rig.pelvisY
    pelvis.rotation.set(0, 0, 0)
    chest.rotation.set(0, 0, 0)
    headG.rotation.set(0, 0, 0)
    const limbs = [ua, ub, fa, fb, hl, hr, sl, sr]
    for (let i = 0; i < limbs.length; i++) limbs[i].rotation.set(0, 0, 0)
    ua.rotation.z = -0.08
    ub.rotation.z = 0.08
    if (action === 'walk' || action === 'run') {
      const run = action === 'run'
      const ph = t * (run ? 9.8 : 6.2)
      const s = Math.sin(ph)
      const sw = run ? 0.95 : 0.55
      hl.rotation.x = -sw * s
      hr.rotation.x = sw * s
      sl.rotation.x = Math.max(0, Math.sin(ph + 0.75)) * (run ? 1.35 : 0.85)
      sr.rotation.x = Math.max(0, Math.sin(ph + 0.75 + Math.PI)) * (run ? 1.35 : 0.85)
      const armSw = run ? 0.85 : 0.5
      ua.rotation.x = armSw * s
      ub.rotation.x = -armSw * s
      ua.rotation.z = -0.1
      ub.rotation.z = 0.1
      fa.rotation.x = -(run ? 1.05 : 0.38) - (run ? 0.25 : 0.12) * Math.max(0, s)
      fb.rotation.x = -(run ? 1.05 : 0.38) - (run ? 0.25 : 0.12) * Math.max(0, -s)
      chest.rotation.x = run ? 0.24 : 0.07
      chest.rotation.y = s * (run ? 0.1 : 0.06)
      pelvis.rotation.y = -s * (run ? 0.12 : 0.07)
      pelvis.position.y = rig.pelvisY + Math.abs(Math.sin(ph)) * rig.h * (run ? 0.035 : 0.018) - (run ? rig.h * 0.015 : 0)
    } else if (action === 'wave') {
      const wv = Math.sin(t * 7.5)
      ub.rotation.z = 2.15 + 0.24 * wv
      ub.rotation.x = -0.12
      fb.rotation.z = 0.35 + 0.22 * wv
      fb.rotation.x = -0.18
      headG.rotation.z = 0.06 * Math.sin(t * 2.0)
      chest.rotation.y = -0.08
      pelvis.position.y = rig.pelvisY + Math.sin(t * 2.2) * rig.h * 0.004
    } else if (action === 'point') {
      ub.rotation.x = -1.45
      ub.rotation.z = 0.12
      fb.rotation.x = -0.05
      headG.rotation.x = 0.05
      chest.rotation.y = -0.1
    } else if (action === 'talk') {
      const g = Math.sin(t * 3.4)
      const g2 = Math.sin(t * 4.3 + 1.1)
      ua.rotation.x = -0.35 + g * 0.16
      ub.rotation.x = -0.35 - g2 * 0.16
      ua.rotation.z = -0.22
      ub.rotation.z = 0.22
      fa.rotation.x = -0.95 + g * 0.24
      fb.rotation.x = -0.95 - g2 * 0.24
      headG.rotation.x = 0.04 * Math.sin(t * 2.2)
      chest.rotation.y = 0.05 * Math.sin(t * 1.8)
      pelvis.position.y = rig.pelvisY + 0.004 * rig.h * Math.sin(t * 2.6)
    } else if (action === 'sit') {
      pelvis.position.y = rig.h * 0.26 + Math.sin(t * 1.6) * rig.h * 0.003
      hl.rotation.x = -1.45
      hr.rotation.x = -1.45
      sl.rotation.x = 1.45
      sr.rotation.x = 1.45
      hl.rotation.z = -0.06
      hr.rotation.z = 0.06
      ua.rotation.x = -0.25
      ub.rotation.x = -0.25
      ua.rotation.z = -0.12
      ub.rotation.z = 0.12
      fa.rotation.x = -0.7
      fb.rotation.x = -0.7
      chest.rotation.x = 0.04
    } else if (action === 'idle') {
      pelvis.position.y = rig.pelvisY + Math.sin(t * 1.8) * rig.h * 0.005
      chest.rotation.z = Math.sin(t * 0.9) * 0.025
      headG.rotation.y = Math.sin(t * 0.7) * 0.12
      ua.rotation.x = 0.04 * Math.sin(t * 1.5)
      ub.rotation.x = -0.04 * Math.sin(t * 1.5)
    } else {
      pelvis.position.y = rig.pelvisY + Math.sin(t * 1.6) * rig.h * 0.003
      headG.rotation.y = Math.sin(t * 0.6) * 0.05
    }
  }
  function makeObject(T, spec) {
    const color = new T.Color(spec.color || '#94a3b8')
    const mat = new T.MeshStandardMaterial({ color: color, roughness: 0.55, metalness: 0.05 })
    const size = Array.isArray(spec.size) && spec.size.length >= 3 ? spec.size.map(Number) : [0.6, 1.4, 0.6]
    const w = Math.max(0.05, size[0]), h = Math.max(0.05, size[1]), d = Math.max(0.05, size[2])
    const shape = String(spec.shape || 'box')
    const group = new T.Group()
    const parts = []
    if (shape === 'actor') {
      const widthScale = Math.max(0.6, Math.min(1.6, w / 0.6))
      const thighLen = h * 0.235
      const shinLen = h * 0.225
      const footH = h * 0.035
      const footLen = h * 0.09
      const hipY = thighLen + shinLen + footH
      const torsoLen = h * 0.3
      const torsoR = Math.max(0.06, w * 0.27)
      const limbR = Math.max(0.035, w * 0.085)
      const headR = Math.max(0.09, h * 0.082)
      const neckLen = h * 0.03
      const shoulderHalf = Math.max(limbR * 1.4, h * 0.115 * widthScale)
      const hipHalf = Math.max(limbR, h * 0.062 * widthScale)
      const upperArmLen = h * 0.175
      const forearmLen = h * 0.16
      function addCapsule(parent, radius, length, y) {
        const geo = new T.CapsuleGeometry(radius, Math.max(0.01, length - radius * 2), 4, 10)
        parts.push(geo)
        const mesh = new T.Mesh(geo, mat)
        mesh.position.y = y
        parent.add(mesh)
        return mesh
      }
      const pelvis = new T.Group()
      pelvis.position.y = hipY
      group.add(pelvis)
      const torsoGeo = new T.CapsuleGeometry(Math.min(torsoR, torsoLen * 0.45), Math.max(0.01, torsoLen - Math.min(torsoR, torsoLen * 0.45) * 2), 4, 12)
      parts.push(torsoGeo)
      const torsoMesh = new T.Mesh(torsoGeo, mat)
      torsoMesh.position.y = torsoLen * 0.5
      pelvis.add(torsoMesh)
      const chest = new T.Group()
      chest.position.y = torsoLen
      pelvis.add(chest)
      const headG = new T.Group()
      headG.position.y = neckLen
      chest.add(headG)
      const neckGeo = new T.CylinderGeometry(limbR * 0.72, limbR * 0.82, neckLen + torsoR * 0.25, 12)
      parts.push(neckGeo)
      const neckMesh = new T.Mesh(neckGeo, mat)
      neckMesh.position.y = (neckLen + torsoR * 0.25) / 2 - torsoR * 0.1
      chest.add(neckMesh)
      const headGeo = new T.SphereGeometry(headR, 20, 14)
      parts.push(headGeo)
      const headMesh = new T.Mesh(headGeo, mat)
      headMesh.position.y = neckLen + headR * 0.82
      headG.add(headMesh)
      const noseGeo = new T.ConeGeometry(headR * 0.22, headR * 0.68, 10)
      parts.push(noseGeo)
      const noseMesh = new T.Mesh(noseGeo, mat)
      noseMesh.rotation.x = Math.PI / 2
      noseMesh.position.set(0, neckLen + headR * 0.82, headR * 0.92)
      headG.add(noseMesh)
      const rig = { pelvis: pelvis, pelvisY: hipY, chest: chest, head: headG, h: h, upperArmL: null, upperArmR: null, forearmL: null, forearmR: null, hipL: null, hipR: null, shinL: null, shinR: null }
      for (const side of [-1, 1]) {
        const shoulder = new T.Group()
        shoulder.position.set(side * shoulderHalf, -torsoLen * 0.06, 0)
        chest.add(shoulder)
        addCapsule(shoulder, limbR * 0.92, upperArmLen, -upperArmLen / 2)
        const elbow = new T.Group()
        elbow.position.y = -upperArmLen
        shoulder.add(elbow)
        addCapsule(elbow, limbR * 0.82, forearmLen, -forearmLen / 2)
        const handGeo = new T.SphereGeometry(limbR * 1.05, 12, 10)
        parts.push(handGeo)
        const hand = new T.Mesh(handGeo, mat)
        hand.position.y = -forearmLen - limbR * 0.55
        elbow.add(hand)
        if (side < 0) { rig.upperArmL = shoulder; rig.forearmL = elbow } else { rig.upperArmR = shoulder; rig.forearmR = elbow }
      }
      for (const side of [-1, 1]) {
        const hip = new T.Group()
        hip.position.set(side * hipHalf, 0, 0)
        pelvis.add(hip)
        addCapsule(hip, limbR, thighLen, -thighLen / 2)
        const knee = new T.Group()
        knee.position.y = -thighLen
        hip.add(knee)
        addCapsule(knee, limbR * 0.9, shinLen, -shinLen / 2)
        const footGeo = new T.BoxGeometry(limbR * 2.4, footH, footLen)
        parts.push(footGeo)
        const foot = new T.Mesh(footGeo, mat)
        foot.position.set(0, -shinLen - footH / 2, footLen * 0.18)
        knee.add(foot)
        if (side < 0) { rig.hipL = hip; rig.shinL = knee } else { rig.hipR = hip; rig.shinR = knee }
      }
      return { group: group, mat: mat, parts: parts, spec: spec, rig: rig }
    } else if (shape === 'sphere') {
      const geo = new T.SphereGeometry(Math.max(w, h, d) / 2, 20, 14)
      const mesh = new T.Mesh(geo, mat)
      mesh.position.y = Math.max(w, h, d) / 2
      group.add(mesh)
      parts.push(geo)
    } else if (shape === 'cylinder') {
      const geo = new T.CylinderGeometry(w / 2, w / 2, h, 20)
      const mesh = new T.Mesh(geo, mat)
      mesh.position.y = h / 2
      group.add(mesh)
      parts.push(geo)
    } else if (shape === 'cone') {
      const geo = new T.ConeGeometry(w / 2, h, 20)
      const mesh = new T.Mesh(geo, mat)
      mesh.position.y = h / 2
      group.add(mesh)
      parts.push(geo)
    } else if (shape === 'capsule') {
      const radius = Math.max(0.05, w / 2)
      const len = Math.max(0.05, h - radius * 2)
      const geo = new T.CapsuleGeometry(radius, len, 4, 10)
      const mesh = new T.Mesh(geo, mat)
      mesh.position.y = h / 2
      group.add(mesh)
      parts.push(geo)
    } else {
      const geo = new T.BoxGeometry(w, h, d)
      const mesh = new T.Mesh(geo, mat)
      mesh.position.y = h / 2
      group.add(mesh)
      parts.push(geo)
    }
    return { group: group, mat: mat, parts: parts, spec: spec }
  }
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.T = T
      this.width = host.width
      this.height = host.height
      this.params = params
      const family = host.fontFamily
      if (!family) throw new Error('project font is not loaded for this motion component')
      this.family = family
      const fallbackScene = { background: '#05070d', ground: { color: '#0f172a', grid: true }, objects: [], lights: [] }
      const sceneSpec = parseJSON(params.scene, fallbackScene) || fallbackScene
      const cameraSpec = parseJSON(params.camera, []) || []
      this.sceneSpec = sceneSpec
      this.cameraSpec = cameraSpec
      let backdropBitmap = null
      if (params.backdrop && typeof host.loadImage === 'function') {
        try { backdropBitmap = await host.loadImage(String(params.backdrop)) } catch (_) { backdropBitmap = null }
      }
      const hasBackdrop = !!backdropBitmap
      this.backdropBitmap = backdropBitmap
      const transparent = params.transparent === true || String(sceneSpec.background ?? '').toLowerCase() === 'transparent'
      this.transparent = transparent
      const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
      renderer.setPixelRatio(1)
      renderer.setSize(host.width, host.height, false)
      if (transparent) {
        renderer.setClearColor(0x000000, 0)
      } else {
        renderer.setClearColor(new T.Color(sceneSpec.background || '#05070d'), 1)
      }
      this.renderer = renderer
      const scene = new T.Scene()
      this.scene = scene
      const aspect = host.width / Math.max(1, host.height)
      const camera = new T.PerspectiveCamera(40, aspect, 0.05, 200)
      this.camera = camera
      scene.add(camera)
      this.disposables = []
      const groundSpec = sceneSpec.ground || {}
      const seeThrough = transparent || hasBackdrop
      if (!seeThrough) {
        const groundGeo = new T.PlaneGeometry(60, 60)
        const groundMat = new T.MeshStandardMaterial({ color: new T.Color(groundSpec.color || '#0f172a'), roughness: 0.9, metalness: 0.05 })
        const ground = new T.Mesh(groundGeo, groundMat)
        ground.rotation.x = -Math.PI / 2
        scene.add(ground)
        this.disposables.push(groundGeo, groundMat)
      }
      if (params.grid !== false && groundSpec.grid !== false && T.GridHelper) {
        const grid = new T.GridHelper(30, 30, new T.Color(seeThrough ? '#93c5fd' : '#475569'), new T.Color(seeThrough ? '#38bdf8' : '#1e293b'))
        grid.position.y = 0.003
        if (seeThrough && grid.material) {
          grid.material.transparent = true
          grid.material.opacity = 0.45
          grid.material.depthWrite = false
        }
        scene.add(grid)
        this.disposables.push(grid)
      }
      if (backdropBitmap) {
        const backdropTex = new T.Texture(backdropBitmap)
        backdropTex.needsUpdate = true
        if ('SRGBColorSpace' in T) backdropTex.colorSpace = T.SRGBColorSpace
        this.disposables.push(backdropTex)
        const dim = Math.max(0, Math.min(0.8, Number(params.backdropDim ?? 0.2)))
        const shade = 1 - dim
        const mode = String(params.backdropMode ?? 'cylinder')
        if (mode === 'screen') {
          const cw = 1280
          const ch = Math.max(2, Math.round(cw * host.height / Math.max(1, host.width)))
          const cv = new OffscreenCanvas(cw, ch)
          const cc = cv.getContext('2d')
          if (cc) {
            const fit = Math.max(cw / backdropBitmap.width, ch / backdropBitmap.height)
            const dw = backdropBitmap.width * fit
            const dh = backdropBitmap.height * fit
            cc.drawImage(backdropBitmap, (cw - dw) / 2, (ch - dh) / 2, dw, dh)
            const coverTex = new T.CanvasTexture(cv)
            if ('SRGBColorSpace' in T) coverTex.colorSpace = T.SRGBColorSpace
            this.disposables.push(coverTex)
            const halfH = Math.tan(40 * Math.PI / 360)
            const halfW = halfH * (host.width / Math.max(1, host.height))
            const bgGeo = new T.PlaneGeometry(halfW * 2, halfH * 2)
            const bgMat = new T.MeshBasicMaterial({ map: coverTex, color: new T.Color(shade, shade, shade), depthTest: false, depthWrite: false, toneMapped: false })
            const bgMesh = new T.Mesh(bgGeo, bgMat)
            bgMesh.position.set(0, 0, -1)
            bgMesh.renderOrder = -1000
            camera.add(bgMesh)
            this.disposables.push(bgGeo, bgMat)
          }
        } else {
          const aspect = backdropBitmap.width / Math.max(1, backdropBitmap.height)
          const R = 11
          const H = 16
          const theta = Math.max(0.6, Math.min(3.4, (H * aspect) / R))
          const geo = new T.CylinderGeometry(R, R, H, 64, 1, true, Math.PI - theta / 2, theta)
          const mat = new T.MeshBasicMaterial({ map: backdropTex, color: new T.Color(shade, shade, shade), side: T.BackSide, toneMapped: false })
          const mesh = new T.Mesh(geo, mat)
          mesh.position.y = -1.5
          const holder = new T.Group()
          holder.rotation.y = (Number(params.backdropRotation ?? 0) || 0) * Math.PI / 180
          holder.add(mesh)
          scene.add(holder)
          this.disposables.push(geo, mat)
        }
        this.hasBackdrop = true
      }
      const lights = Array.isArray(sceneSpec.lights) && sceneSpec.lights.length > 0 ? sceneSpec.lights : [{ color: '#ffffff', intensity: 2, at: [3, 5, 4] }]
      for (const lightSpec of lights) {
        const light = new T.DirectionalLight(new T.Color(lightSpec.color || '#ffffff'), Number(lightSpec.intensity ?? 2))
        const at = Array.isArray(lightSpec.at) && lightSpec.at.length >= 3 ? lightSpec.at : [3, 5, 4]
        light.position.set(Number(at[0]), Number(at[1]), Number(at[2]))
        scene.add(light)
      }
      scene.add(new T.HemisphereLight(new T.Color('#93c5fd'), new T.Color('#0f172a'), 0.55))
      this.objects = []
      const objects = Array.isArray(sceneSpec.objects) ? sceneSpec.objects : []
      for (const spec of objects) {
        const made = makeObject(T, spec || {})
        scene.add(made.group)
        this.objects.push(made)
        for (const geo of made.parts) this.disposables.push(geo)
        this.disposables.push(made.mat)
      }
      this.hudCanvas = null
      this.hudTexture = null
      this.hudMesh = null
      if (params.hud !== false) {
        const cw = 1280
        const ch = Math.max(360, Math.round(cw * host.height / Math.max(1, host.width)))
        this.hudW = cw
        this.hudH = ch
        this.hudCanvas = new OffscreenCanvas(cw, ch)
        this.hudCtx = this.hudCanvas.getContext('2d')
        this.hudTexture = new T.CanvasTexture(this.hudCanvas)
        if ('SRGBColorSpace' in T) this.hudTexture.colorSpace = T.SRGBColorSpace
        const hudGeo = new T.PlaneGeometry(1, 1)
        const hudMat = new T.MeshBasicMaterial({ map: this.hudTexture, transparent: true, depthTest: false, depthWrite: false, toneMapped: false })
        this.hudMesh = new T.Mesh(hudGeo, hudMat)
        this.hudMesh.renderOrder = 999
        camera.add(this.hudMesh)
        this.disposables.push(hudGeo, hudMat, this.hudTexture)
      }
    },
    renderFrame(time) {
      const T = this.T
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const cam = sampleCamera(this.cameraSpec, time)
      this.camera.position.set(cam.pos[0], cam.pos[1], cam.pos[2])
      this.camera.lookAt(cam.look[0], cam.look[1], cam.look[2])
      if (Math.abs(this.camera.fov - cam.fov) > 0.01) {
        this.camera.fov = cam.fov
        this.camera.updateProjectionMatrix()
      }
      for (const item of this.objects || []) {
        const spec = item.spec || {}
        const base = Array.isArray(spec.at) && spec.at.length >= 3 ? [Number(spec.at[0]), Number(spec.at[1]), Number(spec.at[2])] : [0, 0, 0]
        const pos = sampleAnim(spec.anim, time, base)
        item.group.position.set(pos[0], pos[1], pos[2])
        if (spec.rot && Array.isArray(spec.rot) && spec.rot.length >= 3) {
          item.group.rotation.set(Number(spec.rot[0]) || 0, Number(spec.rot[1]) || 0, Number(spec.rot[2]) || 0)
        } else if (item.rig && Array.isArray(spec.anim) && spec.anim.length >= 2) {
          const action = String(spec.action || 'walk').toLowerCase()
          if (action === 'walk' || action === 'run') {
            const p0 = sampleAnim(spec.anim, time - 0.08, base)
            const p1 = sampleAnim(spec.anim, time + 0.08, base)
            const dx = p1[0] - p0[0]
            const dz = p1[2] - p0[2]
            if (dx * dx + dz * dz > 0.0001) item.group.rotation.y = Math.atan2(dx, dz)
          }
        }
        if (item.rig) animateActorRig(item.rig, spec, time)
      }
      if (this.hudMesh && this.hudCtx) {
        const h = 2 * Math.tan((this.camera.fov * Math.PI / 180) / 2)
        this.hudMesh.position.set(0, 0, -1)
        this.hudMesh.scale.set(h * this.camera.aspect, h, 1)
        this.drawHud(time, cam.fov)
      }
      this.renderer.render(this.scene, this.camera)
    },
    drawHud(time, fov) {
      const ctx = this.hudCtx
      const W = this.hudW
      const H = this.hudH
      const p = this.params
      const family = this.family
      const u = Math.min(W, H)
      const dur = Math.max(0.2, Number(p.duration ?? 4))
      const prog = Math.min(1, Math.max(0, time / dur))
      ctx.clearRect(0, 0, W, H)
      // safe-frame corner brackets
      const inset = Math.round(u * 0.035)
      const len = Math.round(u * 0.06)
      ctx.strokeStyle = 'rgba(255,255,255,0.28)'
      ctx.lineWidth = Math.max(2, u * 0.0025)
      ctx.beginPath()
      ctx.moveTo(inset, inset + len); ctx.lineTo(inset, inset); ctx.lineTo(inset + len, inset)
      ctx.moveTo(W - inset, inset + len); ctx.lineTo(W - inset, inset); ctx.lineTo(W - inset - len, inset)
      ctx.moveTo(inset, H - inset - len); ctx.lineTo(inset, H - inset); ctx.lineTo(inset + len, H - inset)
      ctx.moveTo(W - inset, H - inset - len); ctx.lineTo(W - inset, H - inset); ctx.lineTo(W - inset - len, H - inset)
      ctx.stroke()
      // shot label
      const shot = String(p.shot ?? '').trim()
      const notes = String(p.notes ?? '').trim()
      const shotSize = Math.max(18, Math.round(u * 0.046))
      const noteSize = Math.max(12, Math.round(u * 0.03))
      ctx.textBaseline = 'middle'
      ctx.textAlign = 'left'
      let tx = inset + Math.round(shotSize * 0.9)
      let ty = inset + Math.round(shotSize * 0.9)
      if (shot) {
        ctx.font = '800 ' + shotSize + 'px ' + family
        const tw = ctx.measureText(shot).width
        const padX = shotSize * 0.7
        const bh = shotSize * 1.7
        ctx.fillStyle = 'rgba(2,6,23,0.72)'
        ctx.beginPath()
        ctx.roundRect(tx - padX, ty - bh / 2, tw + padX * 2 + shotSize * 0.5, bh, bh * 0.28)
        ctx.fill()
        ctx.fillStyle = '#38bdf8'
        ctx.beginPath()
        ctx.roundRect(tx - padX + shotSize * 0.24, ty - bh * 0.3, Math.max(4, shotSize * 0.14), bh * 0.6, shotSize * 0.07)
        ctx.fill()
        ctx.fillStyle = '#ffffff'
        ctx.fillText(shot, tx + shotSize * 0.15, ty + shotSize * 0.05)
        ty += bh * 0.9
      }
      if (notes) {
        ctx.font = '600 ' + noteSize + 'px ' + family
        ctx.fillStyle = 'rgba(2,6,23,0.6)'
        const nw = ctx.measureText(notes).width
        const nh = noteSize * 1.6
        ctx.beginPath()
        ctx.roundRect(tx - noteSize * 0.6, ty - nh / 2, nw + noteSize * 1.2, nh, nh * 0.3)
        ctx.fill()
        ctx.fillStyle = 'rgba(255,255,255,0.82)'
        ctx.fillText(notes, tx, ty + noteSize * 0.04)
      }
      // PREVIZ tag top right
      const tag = 'PREVIZ'
      const tagSize = Math.max(12, Math.round(u * 0.028))
      ctx.font = '800 ' + tagSize + 'px ' + family
      const tagW = ctx.measureText(tag).width + tagSize * 2
      const tagH = tagSize * 1.7
      const tagX = W - inset - tagW
      const tagY = inset
      ctx.fillStyle = 'rgba(2,6,23,0.65)'
      ctx.beginPath()
      ctx.roundRect(tagX, tagY, tagW, tagH, tagH * 0.3)
      ctx.fill()
      ctx.strokeStyle = 'rgba(56,189,248,0.75)'
      ctx.lineWidth = Math.max(1.5, u * 0.002)
      ctx.stroke()
      ctx.fillStyle = '#38bdf8'
      ctx.beginPath()
      ctx.arc(tagX + tagSize * 0.7, tagY + tagH / 2, Math.max(3, tagSize * 0.22), 0, Math.PI * 2)
      ctx.fill()
      ctx.fillStyle = '#ffffff'
      ctx.fillText(tag, tagX + tagSize * 1.15, tagY + tagH / 2 + tagSize * 0.04)
      // bottom HUD
      const barW = Math.round(Math.min(W * 0.34, u * 1.1))
      const barH = Math.max(4, Math.round(u * 0.008))
      const bx = inset
      const by = H - inset - barH
      ctx.fillStyle = 'rgba(255,255,255,0.2)'
      ctx.beginPath()
      ctx.roundRect(bx, by, barW, barH, barH / 2)
      ctx.fill()
      ctx.fillStyle = '#38bdf8'
      ctx.beginPath()
      ctx.roundRect(bx, by, Math.max(1, barW * prog), barH, barH / 2)
      ctx.fill()
      const tc = 'T+' + time.toFixed(2) + 's / ' + dur.toFixed(2) + 's'
      const tcSize = Math.max(12, Math.round(u * 0.032))
      ctx.font = '700 ' + tcSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.88)'
      ctx.textBaseline = 'bottom'
      ctx.fillText(tc, bx, by - barH * 1.6)
      ctx.textAlign = 'right'
      ctx.fillStyle = 'rgba(255,255,255,0.68)'
      ctx.fillText('FOV ' + Math.round(fov) + '°', W - inset, by + barH)
      this.hudTexture.needsUpdate = true
    },
    dispose() {
      for (const item of this.disposables ?? []) {
        if (item && typeof item.dispose === 'function') item.dispose()
      }
      this.disposables = []
      this.objects = []
      if (this.hudMesh && this.camera) this.camera.remove(this.hudMesh)
      this.hudMesh = null
      if (this.backdropBitmap && typeof this.backdropBitmap.close === 'function') this.backdropBitmap.close()
      this.backdropBitmap = null
      this.renderer?.dispose?.()
      this.renderer = null
    },
  })
})()
`},"builtin/product-stand":{manifest:df,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.product = null
    if (params.image && typeof host.loadImage === 'function') {
      try { this.product = await host.loadImage(String(params.image)) } catch (_) { this.product = null }
    }
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const mode = String(p.mode ?? 'float')
    const dur = Math.max(0.2, Number(p.duration ?? 1))
    const enter = easeOut(clamp(time / 0.4))
    const cx = W / 2
    const floorY = H * 0.74
    const bg = ctx.createRadialGradient(cx, H * 0.5, H * 0.05, cx, H * 0.6, Math.max(W, H) * 0.75)
    bg.addColorStop(0, 'rgba(30,41,59,0.95)')
    bg.addColorStop(0.55, '#0b1220')
    bg.addColorStop(1, '#05070d')
    ctx.fillStyle = bg
    ctx.fillRect(0, 0, W, H)
    const glow = ctx.createRadialGradient(cx, floorY, 10, cx, floorY, Math.min(W, H) * 0.5)
    glow.addColorStop(0, accent)
    glow.addColorStop(0.35, 'rgba(0,0,0,0)')
    ctx.save()
    ctx.globalAlpha = 0.28 * enter
    ctx.fillStyle = glow
    ctx.fillRect(0, 0, W, H)
    ctx.restore()
    // pedestal
    const pedW = Math.min(W * 0.46, H * 0.62)
    const pedH = pedW * 0.2
    ctx.save()
    ctx.globalAlpha = enter
    ctx.fillStyle = 'rgba(15,23,42,0.9)'
    ctx.beginPath()
    ctx.ellipse(cx, floorY + pedH * 0.55, pedW / 2, pedH / 2, 0, 0, Math.PI * 2)
    ctx.fill()
    ctx.lineWidth = Math.max(2, H * 0.004)
    ctx.strokeStyle = 'rgba(255,255,255,0.14)'
    ctx.stroke()
    const pulse = 0.85 + 0.15 * Math.sin(time * 2.6)
    ctx.strokeStyle = accent
    ctx.shadowColor = accent
    ctx.shadowBlur = H * 0.03
    ctx.globalAlpha = enter * 0.75 * pulse
    ctx.beginPath()
    ctx.ellipse(cx, floorY + pedH * 0.55, pedW / 2 * pulse, pedH / 2 * pulse, 0, 0, Math.PI * 2)
    ctx.stroke()
    ctx.restore()
    // product image
    const pop = back(clamp(time / dur))
    const bob = mode === 'float' ? Math.sin(time * 1.7) * H * 0.012 : 0
    const swing = mode === 'swing' ? Math.sin(time * 1.5) * 0.06 : 0
    const scalePulse = mode === 'pulse' ? 1 + 0.03 * Math.sin(time * 2.8) : 1
    const img = this.product
    const maxH = H * 0.44
    const maxW = W * 0.5
    if (img) {
      const fit = Math.min(maxW / img.width, maxH / img.height)
      const dw = img.width * fit * (0.8 + 0.2 * pop) * scalePulse
      const dh = img.height * fit * (0.8 + 0.2 * pop) * scalePulse
      const cyp = floorY - dh / 2 + bob
      ctx.save()
      ctx.globalAlpha = clamp(pop * 1.3)
      // shadow
      ctx.fillStyle = 'rgba(0,0,0,0.35)'
      ctx.beginPath()
      ctx.ellipse(cx, floorY + pedH * 0.32, dw * 0.36, pedH * 0.2, 0, 0, Math.PI * 2)
      ctx.fill()
      ctx.translate(cx, cyp)
      ctx.rotate(swing)
      ctx.drawImage(img, -dw / 2, -dh / 2, dw, dh)
      ctx.restore()
    } else {
      ctx.save()
      ctx.globalAlpha = pop
      ctx.fillStyle = 'rgba(255,255,255,0.08)'
      ctx.beginPath()
      ctx.roundRect(cx - maxW * 0.35, floorY - maxH * 0.8, maxW * 0.7, maxH * 0.75, H * 0.03)
      ctx.fill()
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.font = '700 ' + Math.round(H * 0.055) + 'px ' + family
      ctx.fillText('PRODUCT', cx, floorY - maxH * 0.42)
      ctx.restore()
    }
    // title
    const title = String(p.title ?? '').trim()
    if (title) {
      const ts = Math.max(18, Math.round(H * 0.06))
      ctx.save()
      ctx.globalAlpha = enter
      ctx.font = '800 ' + ts + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.shadowColor = 'rgba(0,0,0,0.4)'
      ctx.shadowBlur = ts * 0.3
      ctx.fillText(title, cx, H * 0.16 + (1 - enter) * H * 0.02)
      ctx.restore()
    }
    // price badge
    const price = String(p.price ?? '').trim()
    if (price) {
      const pp = easeOut(clamp((time - dur * 0.35) / 0.5))
      if (pp > 0) {
        const ps = Math.max(16, Math.round(H * 0.052))
        ctx.save()
        ctx.font = '800 ' + ps + 'px ' + family
        const padX = ps * 0.9
        const w = ctx.measureText(price).width + padX * 2
        const h = ps * 1.6
        const bx = cx - w / 2
        const by = H * 0.84 - h / 2
        ctx.globalAlpha = pp
        ctx.translate(cx, H * 0.84)
        const sc = 0.8 + 0.2 * back(pp)
        ctx.scale(sc, sc)
        ctx.translate(-cx, -H * 0.84)
        ctx.fillStyle = accent
        ctx.shadowColor = accent
        ctx.shadowBlur = h * 0.5
        ctx.beginPath()
        ctx.roundRect(bx, by, w, h, h / 2)
        ctx.fill()
        ctx.shadowColor = 'transparent'
        ctx.shadowBlur = 0
        ctx.fillStyle = '#0b1220'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(price, cx, H * 0.84 + ps * 0.04)
        ctx.restore()
      }
    }
  },
  dispose() {
    if (this.product && typeof this.product.close === 'function') this.product.close()
    this.product = null
  },
})
`},"builtin/progress-bar":{manifest:gd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#22c55e')
    const pct = clamp(Number(p.value ?? 0) / 100)
    const duration = Math.max(0.1, Number(p.duration ?? 1.2))
    const intro = easeOut(clamp(time / duration))
    const alpha = easeOut(clamp(time / 0.3))
    const barW = W * 0.76
    const barH = Math.max(10, H * 0.032)
    const x0 = (W - barW) / 2
    const y0 = H * 0.54
    const radius = barH / 2
    const labelSize = Math.max(14, Math.round(H * 0.048))
    const label = String(p.label ?? '')
    const showPct = p.showPercent !== false
    ctx.save()
    ctx.globalAlpha = alpha
    ctx.textBaseline = 'alphabetic'
    ctx.textAlign = 'left'
    ctx.font = '600 ' + labelSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.fillText(label, x0, y0 - barH * 1.8)
    if (showPct) {
      ctx.textAlign = 'right'
      ctx.fillStyle = accent
      ctx.fillText(Math.round(pct * 100 * intro) + '%', x0 + barW, y0 - barH * 1.8)
    }
    ctx.beginPath()
    ctx.roundRect(x0, y0, barW, barH, radius)
    ctx.fillStyle = 'rgba(255,255,255,0.16)'
    ctx.fill()
    const fillW = barW * pct * intro
    if (fillW > 1) {
      const r = Math.min(radius, fillW / 2)
      ctx.save()
      ctx.beginPath()
      ctx.roundRect(x0, y0, Math.max(fillW, r * 2), barH, r)
      ctx.clip()
      const grad = ctx.createLinearGradient(x0, y0, x0 + barW, y0)
      grad.addColorStop(0, accent)
      grad.addColorStop(1, 'rgba(255,255,255,0.9)')
      ctx.fillStyle = grad
      ctx.fillRect(x0, y0, fillW, barH)
      ctx.fillStyle = 'rgba(255,255,255,0.32)'
      ctx.fillRect(x0, y0 + barH * 0.14, fillW, barH * 0.22)
      ctx.restore()
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/promo-badge":{manifest:_d,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    const hexRgb = function (hex) {
      const s = String(hex || '#ef4444').replace('#', '')
      const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
      const n = parseInt(full, 16)
      if (!isFinite(n) || full.length !== 6) return [239, 68, 68]
      return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
    }
    const mix = function (rgb, to, amount) {
      return 'rgb(' + Math.round(rgb[0] + (to - rgb[0]) * amount) + ',' + Math.round(rgb[1] + (to - rgb[1]) * amount) + ',' + Math.round(rgb[2] + (to - rgb[2]) * amount) + ')'
    }
    const rgba = function (rgb, a) { return 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',' + a + ')' }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#ef4444')
    const rgb = hexRgb(accent)
    const headline = String(p.headline ?? '')
    const price = String(p.price ?? '')
    const enter = clamp(time / 0.45)
    const scaleIn = 0.55 + 0.45 * back(enter)
    const wobble = (Number(p.wobble ?? 3) * Math.PI) / 180
    const rotate = enter > 0.6 ? Math.sin(time * 4.2) * wobble * easeOut(clamp((time - 0.6) / 0.5)) : 0
    const cx = W / 2
    const cy = H * 0.36
    const priceSize = Math.max(26, Math.round(H * 0.105))
    const headSize = Math.max(13, Math.round(H * 0.042))
    ctx.save()
    ctx.translate(cx, cy)
    ctx.rotate(rotate)
    ctx.scale(scaleIn, scaleIn)
    ctx.globalAlpha = easeOut(clamp(time / 0.3))
    ctx.font = '700 ' + priceSize + 'px ' + family
    const priceW = ctx.measureText(price).width
    ctx.font = '600 ' + headSize + 'px ' + family
    const headW = headline ? ctx.measureText(headline).width : 0
    const badgeW = Math.max(W * 0.36, Math.max(priceW, headW) + H * 0.12)
    const badgeH = H * 0.19
    const radius = badgeH * 0.24
    if (p.pulse !== false && time > 0.4) {
      const cycle = ((time - 0.4) % 1.4) / 1.4
      const grow = badgeH * 0.22 * cycle
      ctx.save()
      ctx.globalAlpha = (1 - cycle) * 0.55 * easeOut(clamp((time - 0.4) / 0.4))
      ctx.lineWidth = Math.max(2, badgeH * 0.03)
      ctx.strokeStyle = rgba(rgb, 1)
      ctx.beginPath()
      ctx.roundRect(-badgeW / 2 - grow, -badgeH / 2 - grow, badgeW + grow * 2, badgeH + grow * 2, radius + grow)
      ctx.stroke()
      ctx.restore()
    }
    ctx.shadowColor = 'rgba(0,0,0,0.35)'
    ctx.shadowBlur = badgeH * 0.22
    ctx.shadowOffsetY = badgeH * 0.06
    const grad = ctx.createLinearGradient(-badgeW / 2, -badgeH / 2, badgeW / 2, badgeH / 2)
    grad.addColorStop(0, mix(rgb, 255, 0.18))
    grad.addColorStop(1, mix(rgb, 0, 0.22))
    ctx.fillStyle = grad
    ctx.beginPath()
    ctx.roundRect(-badgeW / 2, -badgeH / 2, badgeW, badgeH, radius)
    ctx.fill()
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.shadowOffsetY = 0
    ctx.lineWidth = Math.max(1.5, badgeH * 0.018)
    ctx.strokeStyle = 'rgba(255,255,255,0.4)'
    ctx.stroke()
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    if (headline) {
      ctx.font = '600 ' + headSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.92)'
      ctx.fillText(headline, 0, -badgeH * 0.24)
    }
    ctx.font = '700 ' + priceSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.fillText(price, 0, badgeH * (headline ? 0.15 : 0.02))
    const sparkPhase = time * 2.4
    for (let i = 0; i < 6; i++) {
      const ang = (i / 6) * Math.PI * 2 + 0.5
      const dist = Math.max(badgeW, badgeH) * (0.62 + 0.06 * Math.sin(sparkPhase + i))
      const sx = Math.cos(ang) * dist
      const sy = Math.sin(ang) * dist * 0.55
      const tw = 0.45 + 0.55 * Math.abs(Math.sin(sparkPhase + i * 1.7))
      ctx.fillStyle = 'rgba(255,255,255,' + (0.55 * tw).toFixed(3) + ')'
      const sr = Math.max(2, H * 0.008) * (0.7 + 0.5 * tw)
      ctx.beginPath()
      ctx.arc(sx, sy, sr, 0, Math.PI * 2)
      ctx.fill()
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/quote-card":{manifest:ef,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#a78bfa')
    const duration = Math.max(0.2, Number(p.duration ?? 1.5))
    const align = String(p.align ?? 'left')
    const quote = String(p.quote ?? '').trim()
    if (!quote) return
    const author = String(p.author ?? '').trim()
    const isWordChar = function (code) {
      return (code >= 48 && code <= 57) || (code >= 65 && code <= 90) || (code >= 97 && code <= 122) || code === 95 || code === 39 || code === 45
    }
    const tokens = []
    let pos = 0
    while (pos < quote.length) {
      const code = quote.charCodeAt(pos)
      if (code === 10 || code === 13) { tokens.push({ text: '', newline: true }); pos += 1; continue }
      if (code === 32 || code === 9) { tokens.push({ text: ' ', space: true }); pos += 1; continue }
      if (isWordChar(code)) {
        let j = pos + 1
        while (j < quote.length && isWordChar(quote.charCodeAt(j))) j += 1
        tokens.push({ text: quote.slice(pos, j), space: false })
        pos = j
        continue
      }
      tokens.push({ text: quote[pos], space: false })
      pos += 1
    }
    const panelW = W * 0.78
    const maxTextW = panelW - W * 0.16
    let size = Math.max(20, Math.round(Math.min(H * 0.085, W * 0.055)))
    let lines = []
    for (let attempt = 0; attempt < 22; attempt++) {
      ctx.font = '700 ' + size + 'px ' + family
      lines = [[]]
      let lineW = 0
      for (const tok of tokens) {
        if (tok.newline) {
          if (lines[lines.length - 1].length > 0) lines.push([])
          lineW = 0
          continue
        }
        tok.width = ctx.measureText(tok.text).width
        if (tok.space && lines[lines.length - 1].length === 0) continue
        const isPunct = !tok.space && tok.text.length === 1 && '，。！？、；：,.!?;:”’.'.indexOf(tok.text) >= 0
        if (!tok.space && lineW > 0 && lineW + tok.width > maxTextW && !isPunct) {
          lines.push([])
          lineW = 0
        }
        if (tok.space && lineW === 0) continue
        lines[lines.length - 1].push(tok)
        lineW += tok.width
      }
      lines = lines.filter(function (line) { return line.length > 0 })
      for (const line of lines) {
        while (line.length > 0 && line[line.length - 1].space) line.pop()
      }
      if (lines.length <= 4 && size <= H * 0.09) break
      if (size <= Math.max(16, H * 0.04)) break
      size = Math.round(size * 0.93)
    }
    if (lines.length === 0) return
    const lineH = size * 1.35
    const quoteGlyphSize = Math.max(36, Math.round(H * 0.16))
    const authorSize = Math.max(13, Math.round(H * 0.038))
    const padX = W * 0.06
    const padTop = H * 0.1
    const padBottom = H * 0.06
    const blockH = lines.length * lineH
    const authorH = author ? authorSize * 2.2 : 0
    const panelH = padTop + blockH + authorH + padBottom
    const panelX = (W - panelW) / 2
    const panelY = (H - panelH) / 2
    const alphaIn = easeOut(clamp(time / 0.35))
    ctx.save()
    ctx.globalAlpha = alphaIn
    ctx.translate(0, (1 - alphaIn) * H * 0.02)
    ctx.shadowColor = 'rgba(0,0,0,0.35)'
    ctx.shadowBlur = H * 0.04
    ctx.fillStyle = 'rgba(17,24,39,0.72)'
    ctx.beginPath()
    ctx.roundRect(panelX, panelY, panelW, panelH, H * 0.035)
    ctx.fill()
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.lineWidth = Math.max(1.5, H * 0.002)
    ctx.strokeStyle = 'rgba(255,255,255,0.14)'
    ctx.stroke()
    const glow = ctx.createLinearGradient(panelX, panelY, panelX + panelW, panelY + panelH)
    glow.addColorStop(0, accent)
    glow.addColorStop(1, 'rgba(0,0,0,0)')
    ctx.save()
    ctx.beginPath()
    ctx.roundRect(panelX, panelY, panelW, panelH, H * 0.035)
    ctx.clip()
    ctx.globalAlpha = alphaIn * 0.22
    ctx.fillStyle = glow
    ctx.fillRect(panelX, panelY, panelW, panelH)
    ctx.restore()
    ctx.save()
    ctx.globalAlpha = alphaIn * 0.9
    ctx.font = '800 ' + quoteGlyphSize + 'px ' + family
    ctx.fillStyle = accent
    ctx.textAlign = 'left'
    ctx.textBaseline = 'top'
    ctx.fillText('“', panelX + padX - quoteGlyphSize * 0.08, panelY + padTop - quoteGlyphSize * 0.38)
    ctx.restore()
    ctx.textBaseline = 'middle'
    const textStartY = panelY + padTop + quoteGlyphSize * 0.25
    for (let li = 0; li < lines.length; li++) {
      const line = lines[li]
      const lp = easeOut(clamp((time - 0.18 - li * 0.11) / Math.max(0.25, duration * 0.45)))
      if (lp <= 0) continue
      let lineW = 0
      for (const tok of line) lineW += tok.width
      let x = align === 'center' ? panelX + (panelW - lineW) / 2 : panelX + padX
      const cy = textStartY + li * lineH + lineH / 2 + (1 - lp) * size * 0.45
      ctx.save()
      ctx.globalAlpha = alphaIn * lp
      ctx.font = '700 ' + size + 'px ' + family
      ctx.textAlign = 'left'
      ctx.fillStyle = '#ffffff'
      for (const tok of line) {
        ctx.fillText(tok.text, x, cy)
        x += tok.width
      }
      ctx.restore()
    }
    if (author) {
      const ap = easeOut(clamp((time - duration * 0.65) / Math.max(0.25, duration * 0.35)))
      if (ap > 0) {
        const ay = panelY + padTop + quoteGlyphSize * 0.25 + blockH + authorSize * 1.15
        ctx.save()
        ctx.globalAlpha = alphaIn * ap
        const lineW2 = Math.min(panelW * 0.14, W * 0.06) * ap
        ctx.fillStyle = accent
        ctx.beginPath()
        ctx.roundRect(panelX + padX, ay - authorSize * 0.58, lineW2, Math.max(2, H * 0.004), 2)
        ctx.fill()
        ctx.font = '500 ' + authorSize + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.78)'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(author, panelX + padX + lineW2 + authorSize * 0.6, ay - authorSize * 0.5)
        ctx.restore()
      }
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/ranking-list":{manifest:Sd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    const toNum0 = function (raw) {
      let s = ''
      const str = String(raw ?? '')
      for (let i = 0; i < str.length; i++) {
        const c = str[i]
        if ((c >= '0' && c <= '9') || c === '.' || c === '-') s += c
      }
      const n = Number(s)
      return isFinite(n) ? n : 0
    }
    const rows = []
    const lines = String(params.items ?? '').split(String.fromCharCode(10))
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const parts = trimmed.split('|')
      let label = trimmed
      let valueRaw = trimmed
      let imageRef = ''
      if (parts.length >= 3) {
        imageRef = parts[0].trim()
        label = parts[1].trim()
        valueRaw = parts.slice(2).join('|')
      } else if (parts.length === 2) {
        label = parts[0].trim()
        valueRaw = parts[1]
      }
      rows.push({ label: label, value: toNum0(valueRaw), imageRef: imageRef })
      if (rows.length >= 8) break
    }
    this.rows = rows
    this.thumbs = []
    for (let i = 0; i < rows.length; i++) {
      let img = null
      const ref = rows[i].imageRef
      if (ref && typeof host.loadImage === 'function') {
        try { img = await host.loadImage(ref) } catch (_) { img = null }
      }
      this.thumbs.push(img)
    }
  },
  dispose() {
    for (const img of this.thumbs ?? []) {
      if (img && typeof img.close === 'function') img.close()
    }
    this.thumbs = []
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#f59e0b')
    const unit = String(p.unit ?? '')
    const duration = Math.max(0.2, Number(p.duration ?? 1.4))
    const showBars = p.showBars !== false
    const rows = this.rows || []
    if (rows.length === 0) return
    let maxVal = 0
    for (const r of rows) maxVal = Math.max(maxVal, r.value)
    if (maxVal <= 0) maxVal = 1
    const title = String(p.title ?? '')
    const alphaIn = easeOut(clamp(time / 0.3))
    ctx.save()
    ctx.globalAlpha = alphaIn
    if (title) {
      const titleSize = Math.max(18, Math.round(H * 0.06))
      ctx.font = '800 ' + titleSize + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(title, W * 0.1, H * 0.15)
      ctx.fillStyle = accent
      ctx.fillRect(W * 0.1, H * 0.15 + titleSize * 0.62, titleSize * 2.2, Math.max(3, titleSize * 0.12))
    }
    const listTop = H * 0.25
    const listBottom = H * 0.88
    const n = rows.length
    const rowSlot = Math.min(H * 0.125, (listBottom - listTop) / n)
    const rowH = rowSlot * 0.8
    const listW = W * 0.8
    const left = (W - listW) / 2
    const badge = rowH * 0.56
    const nameSize = Math.max(12, Math.round(Math.min(H * 0.046, rowH * 0.36)))
    const valueSize = Math.max(12, Math.round(Math.min(H * 0.05, rowH * 0.4)))
    for (let i = 0; i < n; i++) {
      const row = rows[i]
      const delay = i * 0.11
      const prog = easeOut(clamp((time - delay) / 0.55))
      if (prog <= 0) continue
      const y = listTop + i * rowSlot + (rowSlot - rowH) / 2
      const offsetX = (1 - prog) * W * 0.1
      ctx.save()
      ctx.globalAlpha = alphaIn * prog
      ctx.translate(offsetX, 0)
      ctx.fillStyle = 'rgba(255,255,255,0.07)'
      ctx.beginPath()
      ctx.roundRect(left, y, listW, rowH, rowH * 0.22)
      ctx.fill()
      ctx.lineWidth = Math.max(1, rowH * 0.015)
      ctx.strokeStyle = 'rgba(255,255,255,0.12)'
      ctx.stroke()
      const bx = left + rowH * 0.22
      const by = y + (rowH - badge) / 2
      ctx.fillStyle = i < 3 ? accent : 'rgba(255,255,255,0.16)'
      ctx.beginPath()
      ctx.roundRect(bx, by, badge, badge, badge * 0.28)
      ctx.fill()
      const badgeSize = Math.round(badge * 0.56)
      ctx.font = '800 ' + badgeSize + 'px ' + family
      ctx.fillStyle = i < 3 ? '#111827' : 'rgba(255,255,255,0.85)'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(String(i + 1), bx + badge / 2, by + badge / 2)
      const thumb = this.thumbs ? this.thumbs[i] : null
      const thumbSize = rowH * 0.62
      let nextX = bx + badge + rowH * 0.22
      if (row.imageRef || thumb) {
        const tx = bx + badge + rowH * 0.16
        const ty = y + (rowH - thumbSize) / 2
        ctx.save()
        ctx.beginPath()
        ctx.roundRect(tx, ty, thumbSize, thumbSize, thumbSize * 0.18)
        ctx.clip()
        if (thumb) {
          const tfit = Math.max(thumbSize / thumb.width, thumbSize / thumb.height)
          const tdw = thumb.width * tfit
          const tdh = thumb.height * tfit
          ctx.drawImage(thumb, tx + (thumbSize - tdw) / 2, ty + (thumbSize - tdh) / 2, tdw, tdh)
        } else {
          ctx.fillStyle = 'rgba(255,255,255,0.14)'
          ctx.fillRect(tx, ty, thumbSize, thumbSize)
        }
        ctx.restore()
        ctx.lineWidth = Math.max(1, rowH * 0.02)
        ctx.strokeStyle = 'rgba(255,255,255,0.2)'
        ctx.beginPath()
        ctx.roundRect(tx, ty, thumbSize, thumbSize, thumbSize * 0.18)
        ctx.stroke()
        nextX = tx + thumbSize + rowH * 0.2
      }
      const textX = nextX
      const rightX = left + listW - rowH * 0.22
      const valueText = Number.isInteger(row.value) ? String(row.value) + unit : row.value.toFixed(1) + unit
      ctx.font = '700 ' + valueSize + 'px ' + family
      ctx.textAlign = 'right'
      ctx.fillStyle = accent
      const valueW = ctx.measureText(valueText).width
      ctx.fillText(valueText, rightX, y + rowH * 0.36)
      const nameMaxW = Math.max(40, rightX - valueW - textX - rowH * 0.12)
      let ns = nameSize
      ctx.font = '700 ' + ns + 'px ' + family
      while (ns > 10 && ctx.measureText(row.label).width > nameMaxW) {
        ns = Math.round(ns * 0.93)
        ctx.font = '700 ' + ns + 'px ' + family
      }
      ctx.textAlign = 'left'
      ctx.fillStyle = '#ffffff'
      ctx.fillText(row.label, textX, y + rowH * 0.36)
      if (showBars) {
        const barX = textX
        const barY = y + rowH * 0.72
        const barW = rightX - textX
        const barH = Math.max(4, rowH * 0.09)
        ctx.fillStyle = 'rgba(255,255,255,0.12)'
        ctx.beginPath()
        ctx.roundRect(barX, barY, barW, barH, barH / 2)
        ctx.fill()
        const fillW = barW * (row.value / maxVal) * prog
        if (fillW > 1) {
          const grad = ctx.createLinearGradient(barX, 0, barX + barW, 0)
          grad.addColorStop(0, accent)
          grad.addColorStop(1, 'rgba(255,255,255,0.9)')
          ctx.fillStyle = grad
          ctx.beginPath()
          ctx.roundRect(barX, barY, Math.max(fillW, barH), barH, barH / 2)
          ctx.fill()
        }
      }
      ctx.restore()
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/score-stars":{manifest:sf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#fbbf24')
    const title = String(p.title ?? '').trim()
    const max = Math.max(1, Math.min(10, Math.round(Number(p.max ?? 5))))
    const target = clamp(Number(p.score ?? 0) / max) * max
    const duration = Math.max(0.2, Number(p.duration ?? 1.2))
    const prog = easeOut(clamp(time / duration))
    const current = target * prog
    const alphaIn = easeOut(clamp(time / 0.3))
    const cx = W / 2
    const cy = H * 0.48
    ctx.save()
    ctx.globalAlpha = alphaIn
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    if (title) {
      const titleSize = Math.max(14, Math.round(H * 0.042))
      ctx.font = '600 ' + titleSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.75)'
      ctx.fillText(title, cx, cy - H * 0.15)
    }
    const scoreSize = Math.max(34, Math.round(H * 0.15))
    const scoreText = (Math.round(current * 10) / 10).toFixed(1)
    ctx.font = '800 ' + scoreSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.shadowColor = accent
    ctx.shadowBlur = scoreSize * 0.2
    const scoreW = ctx.measureText(scoreText).width
    const maxSize = Math.max(14, Math.round(scoreSize * 0.34))
    ctx.font = '600 ' + maxSize + 'px ' + family
    const maxText = '/' + max
    const maxW = ctx.measureText(maxText).width
    const totalW = scoreW + maxSize * 0.35 + maxW
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.font = '800 ' + scoreSize + 'px ' + family
    ctx.fillStyle = '#ffffff'
    ctx.textAlign = 'left'
    ctx.fillText(scoreText, cx - totalW / 2, cy - H * 0.04)
    ctx.font = '600 ' + maxSize + 'px ' + family
    ctx.fillStyle = 'rgba(255,255,255,0.6)'
    ctx.fillText(maxText, cx - totalW / 2 + scoreW + maxSize * 0.35, cy - H * 0.04 + scoreSize * 0.22)
    const starCount = max
    const spacing = Math.min(W * 0.11, H * 0.1, (W * 0.82) / Math.max(1, starCount))
    const starR = spacing * 0.42
    const rowW = (starCount - 1) * spacing
    const rowY = cy + H * 0.09
    const drawStar = function (x, y, r) {
      ctx.beginPath()
      for (let i = 0; i < 10; i++) {
        const ang = -Math.PI / 2 + i * Math.PI / 5
        const rad = i % 2 === 0 ? r : r * 0.45
        const px = x + Math.cos(ang) * rad
        const py = y + Math.sin(ang) * rad
        if (i === 0) ctx.moveTo(px, py)
        else ctx.lineTo(px, py)
      }
      ctx.closePath()
    }
    for (let i = 0; i < starCount; i++) {
      const sx = cx - rowW / 2 + i * spacing
      const pop = easeOut(clamp((time - i * 0.08) / 0.35))
      ctx.save()
      ctx.translate(sx, rowY)
      ctx.scale(0.7 + 0.3 * pop, 0.7 + 0.3 * pop)
      ctx.globalAlpha = alphaIn * clamp(pop * 1.4)
      drawStar(0, 0, starR)
      ctx.fillStyle = 'rgba(255,255,255,0.16)'
      ctx.fill()
      const fillFrac = clamp(current - i)
      if (fillFrac > 0) {
        ctx.save()
        drawStar(0, 0, starR)
        ctx.clip()
        ctx.fillStyle = accent
        ctx.fillRect(-starR, -starR, starR * 2 * fillFrac, starR * 2)
        ctx.restore()
        drawStar(0, 0, starR)
        ctx.strokeStyle = accent
        ctx.lineWidth = Math.max(1.5, starR * 0.08)
        ctx.stroke()
      }
      ctx.restore()
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/screen-mockup":{manifest:pf,code:`
(function () {
  function roundedShape(T, w, h, r) {
    const s = new T.Shape()
    const x = -w / 2, y = -h / 2
    const rr = Math.min(r, w / 2, h / 2)
    s.moveTo(x + rr, y)
    s.lineTo(x + w - rr, y)
    s.quadraticCurveTo(x + w, y, x + w, y + rr)
    s.lineTo(x + w, y + h - rr)
    s.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    s.lineTo(x + rr, y + h)
    s.quadraticCurveTo(x, y + h, x, y + h - rr)
    s.lineTo(x, y + rr)
    s.quadraticCurveTo(x, y, x + rr, y)
    return s
  }
  function roundRectPath(ctx, x, y, w, h, r) {
    const rr = Math.min(r, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + rr, y)
    ctx.lineTo(x + w - rr, y)
    ctx.quadraticCurveTo(x + w, y, x + w, y + rr)
    ctx.lineTo(x + w, y + h - rr)
    ctx.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    ctx.lineTo(x + rr, y + h)
    ctx.quadraticCurveTo(x, y + h, x, y + h - rr)
    ctx.lineTo(x, y + rr)
    ctx.quadraticCurveTo(x, y, x + rr, y)
    ctx.closePath()
  }
  function createScreen(T, device, title, accent, family) {
    let cw = 1280, ch = 800
    if (device === 'phone') { cw = 720; ch = 1440 }
    else if (device === 'tablet') { cw = 930; ch = 1170 }
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    const draw = function (bitmap) {
      ctx.clearRect(0, 0, cw, ch)
      ctx.fillStyle = '#0b1220'
      ctx.fillRect(0, 0, cw, ch)
      let top = 0
      if (device === 'browser') top = 68
      ctx.save()
      ctx.beginPath()
      ctx.rect(0, top, cw, ch - top)
      ctx.clip()
      if (bitmap && bitmap.width && bitmap.height) {
        const fit = Math.max(cw / bitmap.width, (ch - top) / bitmap.height)
        const dw = bitmap.width * fit
        const dh = bitmap.height * fit
        ctx.drawImage(bitmap, (cw - dw) / 2, top + (ch - top - dh) / 2, dw, dh)
      } else {
        const g = ctx.createLinearGradient(0, top, cw, ch)
        g.addColorStop(0, '#111827')
        g.addColorStop(1, accent)
        ctx.fillStyle = g
        ctx.fillRect(0, top, cw, ch - top)
        ctx.fillStyle = 'rgba(255,255,255,0.9)'
        ctx.font = '700 ' + Math.round(cw * 0.075) + 'px ' + family
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText('SCREENSHOT', cw / 2, top + (ch - top) / 2)
      }
      ctx.restore()
      if (device === 'browser') {
        ctx.fillStyle = '#1e293b'
        ctx.fillRect(0, 0, cw, top)
        const colors = ['#f87171', '#fbbf24', '#34d399']
        for (let i = 0; i < 3; i++) {
          ctx.fillStyle = colors[i]
          ctx.beginPath()
          ctx.arc(42 + i * 34, top / 2, 10, 0, Math.PI * 2)
          ctx.fill()
        }
        roundRectPath(ctx, 170, top * 0.2, cw - 230, top * 0.6, top * 0.3)
        ctx.fillStyle = '#0f172a'
        ctx.fill()
        ctx.fillStyle = 'rgba(255,255,255,0.8)'
        ctx.font = '500 ' + Math.round(top * 0.36) + 'px ' + family
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(title || 'vivat.ai', 198, top * 0.52)
      } else if (device === 'phone') {
        roundRectPath(ctx, cw / 2 - 110, 26, 220, 34, 17)
        ctx.fillStyle = '#020617'
        ctx.fill()
      }
      texture.needsUpdate = true
    }
    draw(null)
    return { texture: texture, draw: draw }
  }
  function captionTexture(T, text, accent, family) {
    const cw = 1024
    const ch = 160
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    ctx.clearRect(0, 0, cw, ch)
    let size = 64
    ctx.font = '700 ' + size + 'px ' + family
    while (size > 24 && ctx.measureText(text).width > cw - 80) {
      size = Math.round(size * 0.92)
      ctx.font = '700 ' + size + 'px ' + family
    }
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillStyle = '#ffffff'
    ctx.shadowColor = 'rgba(0,0,0,0.5)'
    ctx.shadowBlur = 16
    ctx.fillText(text, cw / 2, ch * 0.44)
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.fillStyle = accent
    ctx.beginPath()
    ctx.roundRect(cw / 2 - 60, ch * 0.78, 120, 8, 4)
    ctx.fill()
    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    texture.needsUpdate = true
    return texture
  }
  window.VivatMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing')
      this.width = host.width
      this.height = host.height
      this.params = params
      this.host = host
      this.videoRef = String(params.video ?? '').trim()
      const family = host.fontFamily
      if (!family) throw new Error('project font is not loaded for this motion component')
      const accent = String(params.accent ?? '#38bdf8')
      const device = String(params.device ?? 'browser')
      let bitmap = null
      if (params.image && typeof host.loadImage === 'function') {
        try { bitmap = await host.loadImage(String(params.image)) } catch (_) { bitmap = null }
      }
      const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
      renderer.setPixelRatio(1)
      renderer.setSize(host.width, host.height, false)
      renderer.setClearColor(0x000000, 0)
      this.renderer = renderer
      const scene = new T.Scene()
      const aspect = host.width / host.height
      const camera = new T.PerspectiveCamera(38, aspect, 0.1, 100)
      this.scene = scene
      this.camera = camera
      const group = new T.Group()
      scene.add(group)
      this.group = group
      this.disposables = []
      let W = 2.4, H = 1.5, radius = 0.1
      if (device === 'phone') { W = 1.0; H = 2.0; radius = 0.14 }
      else if (device === 'tablet') { W = 1.55; H = 1.95; radius = 0.12 }
      const halfH = H * 0.5 + (String(params.caption ?? '').trim() ? 0.55 : 0.18)
      camera.position.set(0, 0, Math.max(3.0, halfH / Math.tan(19 * Math.PI / 180) * 1.08, W * 0.62 / (Math.tan(19 * Math.PI / 180) * Math.max(0.25, aspect))))
      const bodyGeo = new T.ExtrudeGeometry(roundedShape(T, W * 1.04, H * 1.03, radius), {
        depth: 0.08,
        bevelEnabled: true,
        bevelThickness: 0.025,
        bevelSize: 0.025,
        bevelSegments: 2,
        curveSegments: 12,
        steps: 1,
      })
      bodyGeo.translate(0, 0, -0.02)
      const bodyMat = new T.MeshStandardMaterial({ color: new T.Color(0x0f172a), roughness: 0.3, metalness: 0.55 })
      const body = new T.Mesh(bodyGeo, bodyMat)
      group.add(body)
      this.disposables.push(bodyGeo, bodyMat)
      const screenApi = createScreen(T, device, String(params.title ?? ''), accent, family)
      screenApi.draw(bitmap)
      if (bitmap && typeof bitmap.close === 'function') bitmap.close()
      const texture = screenApi.texture
      this.screenDraw = screenApi.draw
      this.screenTexture = texture
      const screenGeo = new T.PlaneGeometry(W * 0.96, H * 0.96)
      const screenMat = new T.MeshBasicMaterial({ map: texture, transparent: true, toneMapped: false })
      const screen = new T.Mesh(screenGeo, screenMat)
      screen.position.z = 0.1
      screen.renderOrder = 2
      group.add(screen)
      this.disposables.push(texture, screenGeo, screenMat)
      this.screenMat = screenMat
      let captionMesh = null
      const caption = String(params.caption ?? '').trim()
      if (caption) {
        const ctex = captionTexture(T, caption, accent, family)
        const cgeo = new T.PlaneGeometry(2.2, 0.344)
        const cmat = new T.MeshBasicMaterial({ map: ctex, transparent: true, depthWrite: false, toneMapped: false })
        captionMesh = new T.Mesh(cgeo, cmat)
        captionMesh.position.set(0, -H / 2 - 0.28, 0.09)
        group.add(captionMesh)
        this.disposables.push(ctex, cgeo, cmat)
        this.captionMat = cmat
      }
      const glowGeo = new T.PlaneGeometry(W * 1.35, H * 1.25)
      const glowMat = new T.MeshBasicMaterial({ color: new T.Color(accent), transparent: true, opacity: 0.16, depthWrite: false })
      const glow = new T.Mesh(glowGeo, glowMat)
      glow.position.z = -0.12
      group.add(glow)
      this.disposables.push(glowGeo, glowMat)
      this.glowMat = glowMat
      const key = new T.DirectionalLight(0xffffff, 2.0)
      key.position.set(3, 4, 5)
      scene.add(key)
      const rim = new T.PointLight(new T.Color(accent), 12, 12)
      rim.position.set(-2.5, 2.5, 3.5)
      scene.add(rim)
      scene.add(new T.AmbientLight(0xffffff, 0.75))
    },
    async renderFrame(time) {
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
      const back = function (t) {
        if (t <= 0) return 0
        if (t >= 1) return 1
        const c1 = 1.70158
        const c3 = c1 + 1
        return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
      }
      const p = this.params
      const mode = String(p.motion ?? 'float')
      const dur = Math.max(0.2, Number(p.duration ?? 1))
      const enter = clamp(time / dur)
      const eased = easeOut(enter)
      let scale = 0.78 + 0.22 * back(enter)
      if (mode === 'float') {
        this.group.rotation.y = Math.sin(time * 0.85) * 0.26
        this.group.rotation.x = Math.sin(time * 0.65) * 0.1
        this.group.position.y = Math.sin(time * 0.75) * 0.05
      } else if (mode === 'sway') {
        this.group.rotation.y = Math.sin(time * 1.05) * 0.62
        this.group.rotation.z = Math.sin(time * 1.05) * 0.05
        this.group.position.y = Math.sin(time * 1.05) * 0.03
      } else {
        this.group.rotation.y = (1 - eased) * Math.PI * 0.85 + Math.sin(time * 0.85) * 0.16
        this.group.rotation.x = Math.sin(time * 0.65) * 0.05
        scale = 0.8 + 0.2 * eased
      }
      this.group.scale.setScalar(scale)
      const a = easeOut(clamp(time / 0.35))
      this.screenMat.opacity = a
      this.glowMat.opacity = 0.16 * a
      if (this.captionMat) this.captionMat.opacity = a
      if (this.videoRef && this.host && typeof this.host.videoFrame === 'function') {
        let frame = null
        try { frame = await this.host.videoFrame(this.videoRef, time) } catch (_) { frame = null }
        if (frame) {
          this.screenDraw(frame)
          if (typeof frame.close === 'function') frame.close()
        }
      }
      this.renderer.render(this.scene, this.camera)
    },
    dispose() {
      for (const item of this.disposables ?? []) {
        if (item && typeof item.dispose === 'function') item.dispose()
      }
      this.disposables = []
      this.renderer?.dispose?.()
      this.renderer = null
    },
  })
})()
`},"builtin/spec-table":{manifest:bf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    const columns = []
    const heads = String(params.columns ?? '').split('|')
    for (const raw of heads) {
      const t = raw.trim()
      if (t) columns.push(t)
    }
    const rows = []
    const lines = String(params.rows ?? '').split(String.fromCharCode(10))
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const cells = trimmed.split('|')
      for (let i = 0; i < cells.length; i++) cells[i] = cells[i].trim()
      rows.push(cells)
      if (rows.length >= 8) break
    }
    if (columns.length === 0 && rows.length > 0) {
      for (let i = 0; i < rows[0].length; i++) columns.push(i === 0 ? '项目' : '')
    }
    let nCols = columns.length
    for (const r of rows) nCols = Math.max(nCols, r.length)
    while (columns.length < nCols) columns.push('')
    this.columns = columns
    this.rows = rows
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const S = Math.min(W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const duration = Math.max(0.2, Number(p.duration ?? 1.6))
    const columns = this.columns || []
    const rows = this.rows || []
    if (columns.length === 0) return
    const nCols = columns.length
    const nRows = rows.length
    const title = String(p.title ?? '').trim()
    const highlight = Math.max(0, Math.min(nCols, Math.round(Number(p.highlightColumn ?? 0))))
    const zebra = p.zebra !== false
    const tableW = Math.min(W * 0.86, H * 1.42)
    const tableX = (W - tableW) / 2
    const titleSize = Math.max(18, Math.round(Math.min(S * 0.06, tableW * 0.075)))
    const padX = tableW * 0.045
    const colW = new Array(nCols)
    const firstW = nCols <= 2 ? tableW * 0.42 : tableW * 0.34
    colW[0] = firstW
    if (nCols > 1) {
      const rest = (tableW - firstW) / (nCols - 1)
      for (let c = 1; c < nCols; c++) colW[c] = rest
    }
    let rowH = S * 0.075
    const available = H * 0.8 - (title ? titleSize * 2 : 0)
    rowH = Math.max(22, Math.min(rowH, available / (nRows + 1.1)))
    const headerH = rowH * 0.92
    const tableH = headerH + nRows * rowH
    const blockH = (title ? titleSize * 2 : 0) + tableH
    let y0 = (H - blockH) / 2
    ctx.save()
    ctx.globalAlpha = easeOut(clamp(time / 0.35))
    if (title) {
      ctx.font = '800 ' + titleSize + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.shadowColor = 'rgba(0,0,0,0.35)'
      ctx.shadowBlur = S * 0.02
      ctx.fillText(title, tableX, y0 + titleSize * 0.55)
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
      const under = easeOut(clamp(time / 0.55))
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(tableX, y0 + titleSize * 1.15, titleSize * 1.9 * under, Math.max(3, titleSize * 0.12), titleSize * 0.06)
      ctx.fill()
      y0 += titleSize * 2
    }
    ctx.save()
    ctx.shadowColor = 'rgba(0,0,0,0.45)'
    ctx.shadowBlur = S * 0.045
    ctx.shadowOffsetY = S * 0.015
    ctx.fillStyle = 'rgba(12,17,30,0.9)'
    ctx.beginPath()
    ctx.roundRect(tableX, y0, tableW, tableH, S * 0.03)
    ctx.fill()
    ctx.restore()
    ctx.save()
    ctx.beginPath()
    ctx.roundRect(tableX, y0, tableW, tableH, S * 0.03)
    ctx.clip()
    if (highlight > 0) {
      let hx = tableX
      for (let c = 0; c < highlight - 1; c++) hx += colW[c]
      ctx.fillStyle = hexA(accent, 0.11)
      ctx.fillRect(hx, y0, colW[highlight - 1], tableH)
    }
    const headerAlpha = easeOut(clamp((time - 0.1) / 0.4))
    ctx.globalAlpha = headerAlpha
    ctx.fillStyle = 'rgba(255,255,255,0.055)'
    ctx.fillRect(tableX, y0, tableW, headerH)
    for (let c = 0; c < nCols; c++) {
      const cw = colW[c]
      let cx = tableX
      for (let k = 0; k < c; k++) cx += colW[k]
      const isHi = highlight > 0 && c === highlight - 1
      const center = c > 0
      let fs = Math.max(11, Math.round(Math.min(S * 0.029, headerH * 0.42)))
      ctx.font = (isHi ? '800 ' : '700 ') + fs + 'px ' + family
      const maxW0 = cw - padX * 1.4
      while (fs > 9 && ctx.measureText(columns[c]).width > maxW0) {
        fs -= 1
        ctx.font = (isHi ? '800 ' : '700 ') + fs + 'px ' + family
      }
      ctx.fillStyle = isHi ? accent : 'rgba(255,255,255,0.82)'
      ctx.textAlign = center ? 'center' : 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(columns[c], center ? cx + cw / 2 : cx + padX, y0 + headerH / 2)
    }
    if (highlight > 0) {
      let hx = tableX
      for (let c = 0; c < highlight - 1; c++) hx += colW[c]
      ctx.fillStyle = accent
      ctx.fillRect(hx, y0 + headerH - Math.max(2, S * 0.004), colW[highlight - 1], Math.max(2, S * 0.004))
    }
    ctx.globalAlpha = 1
    const baseCell = Math.max(11, Math.round(Math.min(S * 0.032, rowH * 0.4)))
    for (let r = 0; r < nRows; r++) {
      const delay = 0.25 + r * 0.09
      const prog = easeOut(clamp((time - delay) / 0.45))
      if (prog <= 0) continue
      const ry = y0 + headerH + r * rowH
      ctx.save()
      ctx.globalAlpha = prog
      ctx.translate((1 - prog) * S * 0.025, 0)
      if (zebra && r % 2 === 1) {
        ctx.fillStyle = 'rgba(255,255,255,0.035)'
        ctx.fillRect(tableX, ry, tableW, rowH)
      }
      if (r > 0) {
        ctx.fillStyle = 'rgba(255,255,255,0.08)'
        ctx.fillRect(tableX + padX * 0.6, ry, tableW - padX * 1.2, Math.max(1, S * 0.0012))
      }
      for (let c = 0; c < nCols; c++) {
        const cw = colW[c]
        let cx = tableX
        for (let k = 0; k < c; k++) cx += colW[k]
        const raw = rows[r][c] ?? ''
        const isHi = highlight > 0 && c === highlight - 1
        const center = c > 0
        let fs = baseCell
        ctx.font = (isHi ? '800 ' : c === 0 ? '600 ' : '500 ') + fs + 'px ' + family
        const maxW = cw - padX * 1.5
        while (fs > 9 && ctx.measureText(raw).width > maxW) {
          fs -= 1
          ctx.font = (isHi ? '800 ' : c === 0 ? '600 ' : '500 ') + fs + 'px ' + family
        }
        ctx.fillStyle = isHi ? accent : c === 0 ? 'rgba(255,255,255,0.78)' : '#ffffff'
        ctx.textAlign = center ? 'center' : 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(raw, center ? cx + cw / 2 : cx + padX, ry + rowH / 2)
      }
      ctx.restore()
    }
    ctx.restore()
    ctx.restore()
    function hexA(hex, a) {
      const s = String(hex || '#38bdf8').replace('#', '')
      const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
      const n = parseInt(full, 16)
      if (!isFinite(n) || full.length !== 6) return 'rgba(56,189,248,' + a + ')'
      return 'rgba(' + ((n >> 16) & 255) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + a + ')'
    }
  },
  dispose() {},
})
`},"builtin/timeline-events":{manifest:Cf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    const events = []
    const lines = String(params.events ?? '').split(String.fromCharCode(10))
    for (const line of lines) {
      const trimmed = line.trim()
      if (!trimmed) continue
      const parts = trimmed.split('|')
      const when = (parts[0] ?? '').trim()
      const name = (parts[1] ?? '').trim()
      let desc = ''
      if (parts.length > 2) desc = parts.slice(2).join('|').trim()
      if (!when && !name) continue
      if (!name) {
        events.push({ when: '', name: when, desc: desc })
      } else {
        events.push({ when: when, name: name, desc: desc })
      }
      if (events.length >= 6) break
    }
    this.events = events
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    const back = function (t) {
      if (t <= 0) return 0
      if (t >= 1) return 1
      const c1 = 1.70158
      const c3 = c1 + 1
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2)
    }
    ctx.clearRect(0, 0, W, H)
    const S = Math.min(W, H)
    const accent = String(p.accent ?? '#38bdf8')
    const duration = Math.max(0.3, Number(p.duration ?? 2.4))
    const lineTime = Math.max(0.25, duration * 0.82)
    const fLinear = clamp(time / lineTime)
    const lineP = easeOut(fLinear)
    const events = this.events || []
    if (events.length === 0) return
    const n = events.length
    const title = String(p.title ?? '').trim()
    const showDesc = p.showDesc !== false
    const showCards = p.showCards !== false
    const horizontal = String(p.orientation ?? 'auto') === 'horizontal' || (String(p.orientation ?? 'auto') === 'auto' && W >= H)
    const aIn = easeOut(clamp(time / 0.35))
    ctx.save()
    ctx.globalAlpha = aIn
    const marginX = W * 0.07
    const titleSize = Math.max(18, Math.round(Math.min(S * 0.055, H * 0.075)))
    let top = H * 0.08
    if (title) {
      let ts = titleSize
      ctx.font = '800 ' + ts + 'px ' + family
      while (ts > 14 && ctx.measureText(title).width > W - marginX * 2) {
        ts -= 2
        ctx.font = '800 ' + ts + 'px ' + family
      }
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.shadowColor = 'rgba(0,0,0,0.42)'
      ctx.shadowBlur = S * 0.025
      ctx.fillText(title, marginX, top + ts * 0.55)
      ctx.shadowColor = 'transparent'
      ctx.shadowBlur = 0
      const uw = S * 0.085 * easeOut(clamp(time / 0.55))
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.roundRect(marginX, top + ts * 1.28, uw, Math.max(3, S * 0.006), S * 0.003)
      ctx.fill()
      top += ts * 1.9
    } else {
      top = H * 0.1
    }
    const bottom = H * 0.9
    if (horizontal) {
      drawHorizontal()
    } else {
      drawVertical()
    }
    ctx.restore()
    function posOf(i) {
      return n > 1 ? i / (n - 1) : 0.5
    }
    function nodeProg(i, pos) {
      return easeOut(clamp((fLinear - pos * 0.82) / 0.18))
    }
    function wrap(c, raw, maxW, maxLines) {
      const out = []
      const paragraphs = String(raw ?? '').split(String.fromCharCode(10))
      for (const paraRaw of paragraphs) {
        const para = paraRaw.trim()
        if (!para) continue
        let line = ''
        for (let i = 0; i < para.length; i++) {
          const test = line + para[i]
          if (c.measureText(test).width > maxW && line) {
            out.push(line)
            line = para[i]
            if (out.length >= maxLines) break
          } else {
            line = test
          }
        }
        if (out.length >= maxLines) break
        if (line) out.push(line)
        if (out.length >= maxLines) break
      }
      if (out.length >= maxLines) {
        const last = out[out.length - 1] || ''
        const total = raw.length
        let used = 0
        for (const l of out) used += l.length
        if (used < total) {
          let cut = last
          while (cut.length > 1 && c.measureText(cut + '…').width > maxW) cut = cut.slice(0, -1)
          out[out.length - 1] = cut + '…'
        }
      }
      return out
    }
    function drawHorizontal() {
      const axisY = top + (bottom - top) * 0.5
      const startX = marginX + W * 0.055
      const endX = W - marginX - W * 0.055
      const span = endX - startX
      const lineW = Math.max(2, S * 0.0045)
      ctx.save()
      ctx.lineCap = 'round'
      ctx.strokeStyle = 'rgba(255,255,255,0.16)'
      ctx.lineWidth = lineW
      ctx.beginPath()
      ctx.moveTo(startX, axisY)
      ctx.lineTo(endX, axisY)
      ctx.stroke()
      if (lineP > 0) {
        const px = startX + span * lineP
        ctx.strokeStyle = accent
        ctx.shadowColor = accent
        ctx.shadowBlur = S * 0.025
        ctx.beginPath()
        ctx.moveTo(startX, axisY)
        ctx.lineTo(px, axisY)
        ctx.stroke()
        ctx.shadowColor = 'transparent'
        ctx.shadowBlur = 0
      }
      ctx.restore()
      const connector = Math.max(10, S * 0.045)
      let activeIdx = -1
      for (let i = 0; i < n; i++) {
        if (fLinear >= posOf(i) * 0.82) activeIdx = i
      }
      const slotW = n > 1 ? span / (n - 1) : W * 0.5
      const cardW = n > 1 ? Math.min(W * 0.3, slotW * 0.96) : Math.min(W * 0.36, S * 0.6)
      const pad = Math.max(8, Math.min(cardW * 0.075, S * 0.022))
      const avail = Math.max(40, (bottom - top) * 0.5 - connector - S * 0.02)
      for (let i = 0; i < n; i++) {
        const ev = events[i]
        const pos = posOf(i)
        const np = nodeProg(i, pos)
        if (np <= 0) continue
        const nodeX = startX + span * pos
        const above = i % 2 === 0
        const cx = Math.max(marginX + cardW / 2, Math.min(W - marginX - cardW / 2, nodeX))
        const cardX = cx - cardW / 2
        const innerW = cardW - pad * 2
        let scale = 1
        let yearSize = Math.max(11, Math.round(Math.min(S * 0.032, 26)))
        let nameSize = Math.max(13, Math.round(Math.min(S * 0.037, 30)))
        let descSize = Math.max(10, Math.round(Math.min(S * 0.026, 20)))
        let descLines = []
        let blockH = 0
        for (let attempt = 0; attempt < 8; attempt++) {
          yearSize = Math.max(10, Math.round(Math.min(S * 0.032, 26) * scale))
          nameSize = Math.max(12, Math.round(Math.min(S * 0.037, 30) * scale))
          descSize = Math.max(9, Math.round(Math.min(S * 0.026, 20) * scale))
          blockH = 0
          if (ev.when) blockH += yearSize * 1.28
          ctx.font = '800 ' + nameSize + 'px ' + family
          const nameLines = wrap(ctx, ev.name, innerW, 2)
          blockH += nameLines.length * nameSize * 1.3
          descLines = []
          if (showDesc && ev.desc) {
            ctx.font = '500 ' + descSize + 'px ' + family
            descLines = wrap(ctx, ev.desc, innerW, 2)
            blockH += descLines.length * descSize * 1.38 + descSize * 0.25
          }
          if (blockH + pad * 2 <= avail || scale <= 0.62) break
          scale *= 0.9
          if (attempt === 7) break
        }
        const cardH = Math.min(avail, blockH + pad * 2)
        let cardY = above ? axisY - connector - cardH : axisY + connector
        if (cardY < top) cardY = top
        if (cardY + cardH > bottom) cardY = bottom - cardH
        const yStart = above ? axisY - connector : axisY + connector
        const yCardEdge = above ? cardY + cardH : cardY
        ctx.save()
        ctx.globalAlpha = aIn * np
        ctx.strokeStyle = hexA(accent, 0.55)
        ctx.lineWidth = Math.max(1.5, S * 0.0025)
        ctx.beginPath()
        ctx.moveTo(nodeX, yStart)
        ctx.lineTo(nodeX, yCardEdge)
        ctx.stroke()
        ctx.translate(0, (1 - np) * (above ? S * 0.018 : -S * 0.018))
        if (showCards) {
          ctx.shadowColor = 'rgba(0,0,0,0.4)'
          ctx.shadowBlur = S * 0.03
          ctx.shadowOffsetY = S * 0.008
          ctx.fillStyle = 'rgba(10,15,28,0.88)'
          ctx.beginPath()
          ctx.roundRect(cardX, cardY, cardW, cardH, S * 0.02)
          ctx.fill()
          ctx.shadowColor = 'transparent'
          ctx.shadowBlur = 0
          ctx.shadowOffsetY = 0
          ctx.lineWidth = Math.max(1, S * 0.0014)
          ctx.strokeStyle = 'rgba(255,255,255,0.13)'
          ctx.stroke()
          ctx.fillStyle = accent
          ctx.beginPath()
          ctx.roundRect(cardX, cardY + S * 0.018, Math.max(3, S * 0.004), Math.max(12, cardH - S * 0.036), S * 0.002)
          ctx.fill()
        }
        let ty = cardY + pad
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        if (ev.when) {
          ctx.font = '700 ' + yearSize + 'px ' + family
          ctx.fillStyle = accent
          ctx.fillText(ev.when, cardX + pad, ty + yearSize * 0.62)
          ty += yearSize * 1.28
        }
        ctx.font = '800 ' + nameSize + 'px ' + family
        ctx.fillStyle = '#ffffff'
        const nameLines = wrap(ctx, ev.name, innerW, 2)
        for (let li = 0; li < nameLines.length; li++) {
          ctx.fillText(nameLines[li], cardX + pad, ty + nameSize * 0.64)
          ty += nameSize * 1.3
        }
        if (descLines.length > 0) {
          ctx.font = '500 ' + descSize + 'px ' + family
          ctx.fillStyle = 'rgba(255,255,255,0.72)'
          ty += descSize * 0.15
          for (let li = 0; li < descLines.length; li++) {
            ctx.fillText(descLines[li], cardX + pad, ty + descSize * 0.66)
            ty += descSize * 1.38
          }
        }
        ctx.restore()
      }
      const nodeR = Math.max(6, S * 0.016)
      for (let i = 0; i < n; i++) {
        const pos = posOf(i)
        const np = nodeProg(i, pos)
        if (np <= 0) continue
        const nodeX = startX + span * pos
        const sc = back(np)
        ctx.save()
        ctx.globalAlpha = aIn * np
        if (i === activeIdx) {
          const pulse = 0.5 + 0.5 * Math.sin(time * 3)
          ctx.fillStyle = hexA(accent, 0.16 + 0.08 * pulse)
          ctx.beginPath()
          ctx.arc(nodeX, axisY, nodeR * 2.25, 0, Math.PI * 2)
          ctx.fill()
        }
        ctx.fillStyle = np >= 0.99 ? accent : 'rgba(10,16,30,0.96)'
        ctx.strokeStyle = accent
        ctx.lineWidth = Math.max(2, S * 0.004)
        ctx.beginPath()
        ctx.arc(nodeX, axisY, nodeR * sc, 0, Math.PI * 2)
        ctx.fill()
        ctx.stroke()
        ctx.fillStyle = np >= 0.99 ? '#071018' : accent
        ctx.beginPath()
        ctx.arc(nodeX, axisY, nodeR * 0.38 * sc, 0, Math.PI * 2)
        ctx.fill()
        ctx.restore()
      }
    }
    function drawVertical() {
      const axisX = marginX + W * 0.085
      const spanY = bottom - top
      const lineW = Math.max(2, S * 0.0045)
      ctx.save()
      ctx.lineCap = 'round'
      ctx.strokeStyle = 'rgba(255,255,255,0.16)'
      ctx.lineWidth = lineW
      ctx.beginPath()
      ctx.moveTo(axisX, top)
      ctx.lineTo(axisX, bottom)
      ctx.stroke()
      if (lineP > 0) {
        const py = top + spanY * lineP
        ctx.strokeStyle = accent
        ctx.shadowColor = accent
        ctx.shadowBlur = S * 0.025
        ctx.beginPath()
        ctx.moveTo(axisX, top)
        ctx.lineTo(axisX, py)
        ctx.stroke()
        ctx.shadowColor = 'transparent'
        ctx.shadowBlur = 0
      }
      ctx.restore()
      let activeIdx = -1
      for (let i = 0; i < n; i++) {
        if (fLinear >= posOf(i) * 0.82) activeIdx = i
      }
      const textX = axisX + S * 0.06
      const rightEdge = W - marginX
      const pad = Math.max(8, Math.min(S * 0.026, 26))
      const cardX = textX - pad
      const cardW = rightEdge - cardX
      const innerW = cardW - pad * 2
      const nodeR = Math.max(6, S * 0.016)
      const nodePositions = []
      for (let i = 0; i < n; i++) {
        const pos = posOf(i)
        const nodeY = top + spanY * pos
        nodePositions.push(nodeY)
        const np = nodeProg(i, pos)
        if (np <= 0) continue
        const ev = events[i]
        let scale = 1
        let yearSize = Math.max(11, Math.round(Math.min(S * 0.03, 50)))
        let nameSize = Math.max(14, Math.round(Math.min(S * 0.042, 72)))
        let descSize = Math.max(10, Math.round(Math.min(S * 0.028, 46)))
        let descLines = []
        let blockH = 0
        const maxCardH = n > 1 ? Math.max(60, (spanY / (n - 1)) - S * 0.025) : spanY * 0.8
        for (let attempt = 0; attempt < 8; attempt++) {
          yearSize = Math.max(10, Math.round(Math.min(S * 0.03, 50) * scale))
          nameSize = Math.max(13, Math.round(Math.min(S * 0.042, 72) * scale))
          descSize = Math.max(9, Math.round(Math.min(S * 0.028, 46) * scale))
          blockH = 0
          if (ev.when) blockH += yearSize * 1.26
          ctx.font = '800 ' + nameSize + 'px ' + family
          const nameLines = wrap(ctx, ev.name, innerW, 2)
          blockH += nameLines.length * nameSize * 1.28
          descLines = []
          if (showDesc && ev.desc) {
            ctx.font = '500 ' + descSize + 'px ' + family
            descLines = wrap(ctx, ev.desc, innerW, 3)
            blockH += descLines.length * descSize * 1.36 + descSize * 0.2
          }
          if (blockH + pad * 2 <= maxCardH || scale <= 0.6) break
          scale *= 0.9
          if (attempt === 7) break
        }
        const cardH = Math.min(maxCardH, blockH + pad * 2)
        let cardY = nodeY - cardH / 2
        if (i === 0) cardY = Math.max(top, nodeY - cardH * 0.35)
        if (i === n - 1) cardY = Math.min(bottom - cardH, nodeY - cardH * 0.65)
        if (cardY < top) cardY = top
        if (cardY + cardH > bottom) cardY = bottom - cardH
        ctx.save()
        ctx.globalAlpha = aIn * np
        ctx.strokeStyle = hexA(accent, 0.55)
        ctx.lineWidth = Math.max(1.5, S * 0.0025)
        ctx.beginPath()
        ctx.moveTo(axisX + nodeR * 1.5, nodeY)
        ctx.lineTo(cardX, nodeY)
        ctx.stroke()
        ctx.translate((1 - np) * S * 0.035, 0)
        if (showCards) {
          ctx.shadowColor = 'rgba(0,0,0,0.4)'
          ctx.shadowBlur = S * 0.03
          ctx.shadowOffsetY = S * 0.008
          ctx.fillStyle = 'rgba(10,15,28,0.88)'
          ctx.beginPath()
          ctx.roundRect(cardX, cardY, cardW, cardH, S * 0.022)
          ctx.fill()
          ctx.shadowColor = 'transparent'
          ctx.shadowBlur = 0
          ctx.shadowOffsetY = 0
          ctx.lineWidth = Math.max(1, S * 0.0014)
          ctx.strokeStyle = 'rgba(255,255,255,0.13)'
          ctx.stroke()
          ctx.fillStyle = accent
          ctx.beginPath()
          ctx.roundRect(cardX, cardY + S * 0.02, Math.max(3, S * 0.0045), Math.max(14, cardH - S * 0.04), S * 0.002)
          ctx.fill()
        }
        let ty = cardY + pad
        const tx = textX
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        if (ev.when) {
          ctx.font = '700 ' + yearSize + 'px ' + family
          ctx.fillStyle = accent
          ctx.fillText(ev.when, tx, ty + yearSize * 0.62)
          ty += yearSize * 1.26
        }
        ctx.font = '800 ' + nameSize + 'px ' + family
        ctx.fillStyle = '#ffffff'
        const nameLines = wrap(ctx, ev.name, innerW, 2)
        for (let li = 0; li < nameLines.length; li++) {
          ctx.fillText(nameLines[li], tx, ty + nameSize * 0.64)
          ty += nameSize * 1.28
        }
        if (descLines.length > 0) {
          ctx.font = '500 ' + descSize + 'px ' + family
          ctx.fillStyle = 'rgba(255,255,255,0.72)'
          ty += descSize * 0.18
          for (let li = 0; li < descLines.length; li++) {
            ctx.fillText(descLines[li], tx, ty + descSize * 0.64)
            ty += descSize * 1.36
          }
        }
        ctx.restore()
      }
      for (let i = 0; i < n; i++) {
        const pos = posOf(i)
        const np = nodeProg(i, pos)
        if (np <= 0) continue
        const nodeY = nodePositions[i]
        const sc = back(np)
        ctx.save()
        ctx.globalAlpha = aIn * np
        if (i === activeIdx) {
          const pulse = 0.5 + 0.5 * Math.sin(time * 3)
          ctx.fillStyle = hexA(accent, 0.16 + 0.08 * pulse)
          ctx.beginPath()
          ctx.arc(axisX, nodeY, nodeR * 2.25, 0, Math.PI * 2)
          ctx.fill()
        }
        ctx.fillStyle = np >= 0.99 ? accent : 'rgba(10,16,30,0.96)'
        ctx.strokeStyle = accent
        ctx.lineWidth = Math.max(2, S * 0.004)
        ctx.beginPath()
        ctx.arc(axisX, nodeY, nodeR * sc, 0, Math.PI * 2)
        ctx.fill()
        ctx.stroke()
        ctx.fillStyle = np >= 0.99 ? '#071018' : accent
        ctx.beginPath()
        ctx.arc(axisX, nodeY, nodeR * 0.38 * sc, 0, Math.PI * 2)
        ctx.fill()
        ctx.restore()
      }
    }
    function hexA(hex, a) {
      const s = String(hex || '#38bdf8').replace('#', '')
      const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
      const nn = parseInt(full, 16)
      if (!isFinite(nn) || full.length !== 6) return 'rgba(56,189,248,' + a + ')'
      return 'rgba(' + ((nn >> 16) & 255) + ',' + ((nn >> 8) & 255) + ',' + (nn & 255) + ',' + a + ')'
    }
  },
  dispose() {},
})
`},"builtin/title-rise":{manifest:fd,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const params = this.params
    const clamp = (v) => Math.min(1, Math.max(0, v))
    ctx.clearRect(0, 0, W, H)
    const duration = 4
    const enter = clamp(time / 0.8)
    const leave = clamp((time - (duration - 0.6)) / 0.6)
    const progress = 1 - Math.pow(1 - enter, 3)
    const offset = (1 - progress) * (params.rise ?? 36)
    const alpha = progress * (1 - leave)
    const family = this.family
    ctx.save()
    ctx.globalAlpha = alpha
    ctx.fillStyle = String(params.accent ?? '#3b82f6')
    ctx.fillRect(W * 0.08, H * 0.52 + offset, W * 0.12, 6)
    ctx.fillStyle = '#ffffff'
    ctx.textBaseline = 'alphabetic'
    ctx.font = '600 ' + Math.round(H * 0.14) + 'px ' + family
    ctx.fillText(String(params.headline ?? ''), W * 0.08, H * 0.46 + offset)
    ctx.globalAlpha = alpha * 0.72
    ctx.font = Math.round(H * 0.055) + 'px ' + family
    ctx.fillText(String(params.subline ?? ''), W * 0.085, H * 0.62 + offset)
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/vlog-stamp":{manifest:af,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#f43f5e')
    const date = String(p.date ?? '').trim()
    const timeText = String(p.time ?? '').trim()
    const location = String(p.location ?? '').trim()
    const duration = Math.max(0.15, Number(p.duration ?? 0.8))
    if (!date && !timeText && !location) return
    const x0 = W * 0.06
    const y0 = H * 0.1
    const timeSize = Math.max(20, Math.round(H * 0.062))
    const dateSize = Math.max(11, Math.round(H * 0.032))
    const locSize = Math.max(13, Math.round(H * 0.038))
    const dotR = Math.max(4, H * 0.009)
    const measureW = function (text, size, weight) {
      ctx.font = weight + ' ' + size + 'px ' + family
      return ctx.measureText(text).width
    }
    const timeW = timeText ? measureW(timeText, timeSize, '700') : 0
    const dateW = date ? measureW(date, dateSize, '500') : 0
    const locW = location ? measureW(location, locSize, '500') : 0
    const dotBlock = p.rec !== false ? dotR * 3.2 : 0
    const row1W = dotBlock + timeW + (date ? dateSize * 0.9 + dateW : 0)
    const padX = timeSize * 0.55
    const padY = timeSize * 0.35
    const panelW = Math.min(W * 0.88, Math.max(row1W, locW + locSize) + padX * 2)
    const row1H = timeSize * 1.05
    const row2H = location ? locSize * 1.6 : 0
    const panelH = padY * 2 + row1H + row2H
    const enter = easeOut(clamp(time / duration))
    ctx.save()
    ctx.globalAlpha = enter
    ctx.translate(-(1 - enter) * W * 0.06, 0)
    ctx.fillStyle = 'rgba(0,0,0,0.42)'
    ctx.beginPath()
    ctx.roundRect(x0, y0, panelW, panelH, H * 0.02)
    ctx.fill()
    ctx.lineWidth = Math.max(1, H * 0.0018)
    ctx.strokeStyle = 'rgba(255,255,255,0.18)'
    ctx.stroke()
    ctx.fillStyle = accent
    ctx.beginPath()
    ctx.roundRect(x0, y0 + H * 0.012, Math.max(3, W * 0.004), panelH - H * 0.024, W * 0.002)
    ctx.fill()
    let cx = x0 + padX
    const row1Y = y0 + padY + row1H / 2
    if (p.rec !== false) {
      const pulse = 0.75 + 0.25 * Math.abs(Math.sin(time * 4.5))
      ctx.fillStyle = accent
      ctx.shadowColor = accent
      ctx.shadowBlur = dotR * 2.2
      ctx.beginPath()
      ctx.arc(cx + dotR, row1Y, dotR * pulse, 0, Math.PI * 2)
      ctx.fill()
      ctx.shadowBlur = 0
      ctx.shadowColor = 'transparent'
      cx += dotBlock
    }
    if (timeText) {
      ctx.font = '700 ' + timeSize + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(timeText, cx, row1Y)
      cx += timeW + dateSize * 0.9
    }
    if (date) {
      ctx.font = '500 ' + dateSize + 'px ' + family
      ctx.fillStyle = 'rgba(255,255,255,0.75)'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(date, cx, row1Y + timeSize * 0.12)
    }
    if (location) {
      const lp = easeOut(clamp((time - duration * 0.35) / Math.max(0.2, duration * 0.65)))
      if (lp > 0) {
        ctx.save()
        ctx.globalAlpha = enter * lp
        ctx.font = '500 ' + locSize + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.85)'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'middle'
        ctx.fillText(location, x0 + padX, y0 + padY + row1H + row2H * 0.42)
        ctx.restore()
      }
    }
    ctx.restore()
  },
  dispose() {},
})
`},"builtin/waveform-visualizer":{manifest:nf,code:`
window.VivatMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
    const easeOut = function (t) { return 1 - Math.pow(1 - t, 3) }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#a78bfa')
    const style = String(p.style ?? 'bars')
    const count = Math.max(8, Math.min(64, Math.round(Number(p.bars ?? 36))))
    const title = String(p.title ?? '').trim()
    const alphaIn = easeOut(clamp(time / 0.4))
    const hash = function (n) {
      let x = Math.imul((n + 1) >>> 0, 2654435761) >>> 0
      x ^= x >>> 16
      x = Math.imul(x, 2246822519) >>> 0
      x ^= x >>> 13
      x = Math.imul(x, 3266489917) >>> 0
      x ^= x >>> 16
      return (x >>> 0) / 4294967296
    }
    const levelAt = function (i, t) {
      const ph = hash(i) * 6.283
      const a = 0.5 + 0.5 * Math.sin(t * 2.3 + i * 0.42 + ph * 0.3)
      const b = 0.5 + 0.5 * Math.sin(t * 3.7 + i * 0.77 + ph)
      const c = 0.5 + 0.5 * Math.sin(t * 1.1 + ph * 2.1)
      return clamp(0.16 + 0.55 * a * (0.45 + 0.55 * b) + 0.2 * c)
    }
    ctx.save()
    ctx.globalAlpha = alphaIn
    if (style === 'circle') {
      const cx = W / 2
      const cy = H * 0.46
      const R = Math.min(W, H) * 0.22
      for (let i = 0; i < count; i++) {
        const ang = (i / count) * Math.PI * 2 - Math.PI / 2
        const lv = levelAt(i, time)
        const len = R * (0.18 + lv * 0.55)
        const r0 = R
        const r1 = R + len
        const x0 = cx + Math.cos(ang) * r0
        const y0 = cy + Math.sin(ang) * r0
        const x1 = cx + Math.cos(ang) * r1
        const y1 = cy + Math.sin(ang) * r1
        ctx.strokeStyle = accent
        ctx.globalAlpha = alphaIn * (0.35 + 0.65 * lv)
        ctx.lineWidth = Math.max(3, R * 0.035)
        ctx.lineCap = 'round'
        ctx.beginPath()
        ctx.moveTo(x0, y0)
        ctx.lineTo(x1, y1)
        ctx.stroke()
      }
      ctx.globalAlpha = alphaIn
      ctx.lineWidth = Math.max(2, R * 0.022)
      ctx.strokeStyle = accent
      ctx.beginPath()
      ctx.arc(cx, cy, R * 0.84, 0, Math.PI * 2)
      ctx.stroke()
      const pulse = 0.85 + 0.15 * Math.sin(time * 3.1)
      ctx.fillStyle = accent
      ctx.beginPath()
      ctx.arc(cx, cy, R * 0.16 * pulse, 0, Math.PI * 2)
      ctx.fill()
      if (title) {
        const ts = Math.max(14, Math.round(H * 0.042))
        ctx.font = '600 ' + ts + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.82)'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(title, cx, cy + R * 1.92)
      }
    } else {
      const left = W * 0.1
      const right = W * 0.9
      const areaW = right - left
      const cy = style === 'mirror' ? H * 0.55 : H * 0.52
      const maxH = H * 0.34
      const step = areaW / count
      const barW = Math.max(2, step * 0.58)
      const hs = String(accent).replace('#', '')
      const fullHex = hs.length === 3 ? hs.split('').map(function (c) { return c + c }).join('') : hs
      const cn = parseInt(fullHex, 16)
      const rgb = isFinite(cn) && fullHex.length === 6 ? [(cn >> 16) & 255, (cn >> 8) & 255, cn & 255] : [167, 139, 250]
      const accentSoft = 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',0.32)'
      for (let i = 0; i < count; i++) {
        const lv = levelAt(i, time)
        const h = Math.max(4, maxH * lv)
        const x = left + i * step + (step - barW) / 2
        const grad = ctx.createLinearGradient(0, cy - h, 0, cy + (style === 'mirror' ? h : 0))
        grad.addColorStop(0, accent)
        grad.addColorStop(1, accentSoft)
        ctx.fillStyle = grad
        ctx.globalAlpha = alphaIn * (0.55 + 0.45 * lv)
        ctx.beginPath()
        if (style === 'mirror') {
          ctx.roundRect(x, cy - h, barW, h * 2, barW / 2)
        } else {
          ctx.roundRect(x, cy - h, barW, h, barW / 2)
        }
        ctx.fill()
      }
      if (title) {
        const ts = Math.max(14, Math.round(H * 0.042))
        ctx.globalAlpha = alphaIn
        ctx.font = '600 ' + ts + 'px ' + family
        ctx.fillStyle = 'rgba(255,255,255,0.78)'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(title, W / 2, H * 0.86)
      }
    }
    ctx.restore()
  },
  dispose() {},
})
`}};Object.keys(op).sort();var sp=class extends Error{kind;stage;detail;constructor(e,t,n,r){super(e),this.kind=t,this.stage=n,this.detail=r,this.name=`MotionFailureError`}};function cp(e){return e instanceof sp?e:new sp(e instanceof Error?e.message:String(e),`component-error`)}var lp=`
let __motionDefinition = null;
let __motionCanvas = null;
let __motionHostTime = 0;
let __motionAssetBase = null;
let __motionFontFamily = null;
try { if (typeof self.window === 'undefined') self.window = self; } catch (_) {}
// Force software 2D canvases inside the worker: GPU-rasterized OffscreenCanvas 2D can differ by a
// rounding step between otherwise identical renders (visible as a nondeterministic check --render).
;(function () {
  const proto = typeof OffscreenCanvas !== 'undefined' && OffscreenCanvas.prototype;
  if (!proto || typeof proto.getContext !== 'function') return;
  const original = proto.getContext;
  proto.getContext = function (type, options) {
    if (type === '2d') return original.call(this, type, Object.assign({ willReadFrequently: true }, options || {}));
    return original.call(this, type, options);
  };
})();
function __motionSeedRandom(seed) {
  let state = (Number(seed) >>> 0) || 0x9e3779b9;
  self.Math.random = function () {
    state |= 0;
    state = (state + 0x6d2b79f5) | 0;
    let t = Math.imul(state ^ (state >>> 15), 1 | state);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
function __motionResolveAsset(src) {
  if (typeof src !== 'string' || !src.trim()) return null;
  if (/^(https?:|data:|blob:|file:)/i.test(src)) return src;
  if (!__motionAssetBase) return null;
  if (String(src).trim().indexOf('asset:') === 0) {
    const assetId = String(src).trim().slice(6).trim();
    if (!assetId || /[^A-Za-z0-9_-]/.test(assetId)) return null;
    try {
      const baseUrl = new URL(__motionAssetBase);
      // vivat's WebUI preview mounts a bundle under /api/timeline/preview/<token>/bundle/,
      // and serves library assets under the token root (/vivat-asset/<id>).
      const marks = ['/bundle/', '/templates/', '/motion-files/'];
      let root = baseUrl.origin + '/';
      for (const mark of marks) {
        const idx = baseUrl.pathname.indexOf(mark);
        if (idx >= 0) { root = baseUrl.origin + baseUrl.pathname.slice(0, idx + 1); break; }
      }
      return root + 'vivat-asset/' + encodeURIComponent(assetId);
    } catch (_) { return null; }
  }
  try {
    const base = new URL(__motionAssetBase);
    const resolved = new URL(src, base);
    // A relative asset drops the base URL's query; the preview token in it must survive.
    if (resolved.origin === base.origin) {
      for (const [key, value] of base.searchParams) {
        if (!resolved.searchParams.has(key)) resolved.searchParams.set(key, value);
      }
    }
    return resolved.href;
  } catch { return null; }
}
async function __motionLoadImage(src) {
  const url = __motionResolveAsset(src);
  if (!url) return null;
  try {
    const res = await fetch(url);
    if (!res.ok) return null;
    const blob = await res.blob();
    return await createImageBitmap(blob);
  } catch (_) { return null; }
}
let __motionVideoSeq = 0;
const __motionVideoPending = new Map();
function __motionVideoFrame(src, time) {
  return new Promise(function (resolve) {
    const url = __motionResolveAsset(src);
    if (!url) { resolve(null); return; }
    const id = ++__motionVideoSeq;
    const timer = setTimeout(function () {
      const pending = __motionVideoPending.get(id);
      if (pending) { __motionVideoPending.delete(id); pending.resolve(null); }
    }, 8000);
    __motionVideoPending.set(id, { resolve: resolve, timer: timer });
    self.postMessage({ type: 'video-frame-request', id: id, url: url, time: Number(time) || 0 });
  });
}
self.VivatMotion = {
  define: function (definition) {
    __motionDefinition = definition;
  },
};
`,up=`
try {
  Date.now = function () { return Math.round(__motionHostTime * 1000); };
  if (self.performance && typeof self.performance.now === 'function') {
    try {
      Object.defineProperty(self.performance, 'now', {
        value: function () { return __motionHostTime * 1000; },
        configurable: true,
      });
    } catch (_) {}
  }
} catch (_) {}
self.onmessage = async function (event) {
  const message = event && event.data ? event.data : {};
  if (message.type === 'video-frame') {
    const pending = __motionVideoPending.get(message.id);
    if (pending) {
      __motionVideoPending.delete(message.id);
      clearTimeout(pending.timer);
      pending.resolve(message.bitmap || null);
    }
    return;
  }
  try {
    if (message.type === 'init') {
      __motionAssetBase = message.assetBase || null;
      __motionSeedRandom(message.seed);
      __motionHostTime = 0;
      if (!__motionDefinition) {
        throw new Error('component.js did not call VivatMotion.define({...})');
      }
      if (message.font) {
        if (typeof FontFace !== 'function' || !self.fonts || typeof self.fonts.add !== 'function') {
          throw new Error('this browser cannot load project fonts inside a motion worker');
        }
        const face = new FontFace(message.font.family, message.font.bytes);
        await face.load();
        self.fonts.add(face);
        __motionFontFamily = message.font.family;
      } else if (message.fontFamily) {
        __motionFontFamily = message.fontFamily;
      }
      __motionCanvas = new OffscreenCanvas(message.width, message.height);
      if (typeof __motionCanvas.addEventListener === 'function' && !__motionCanvas.__motionLostHook) {
        __motionCanvas.__motionLostHook = true;
        __motionCanvas.addEventListener('webglcontextlost', function (event) {
          if (event && typeof event.preventDefault === 'function') event.preventDefault();
          self.postMessage({ type: 'context-lost' });
        });
      }
      const host = {
        canvas: __motionCanvas,
        width: message.width,
        height: message.height,
        seed: message.seed,
        resolveAsset: __motionResolveAsset,
        loadImage: __motionLoadImage,
        videoFrame: __motionVideoFrame,
        fontFamily: __motionFontFamily,
        THREE: typeof THREE !== 'undefined' ? THREE : undefined,
      };
      await __motionDefinition.mount?.(host, message.params || {});
      self.postMessage({ type: 'ready' });
      return;
    }
    if (message.type === 'render') {
      if (!__motionDefinition || !__motionCanvas) {
        throw new Error('motion component is not mounted');
      }
      __motionHostTime = Number(message.time) || 0;
      await __motionDefinition.renderFrame?.(__motionHostTime);
      const bitmap = __motionCanvas.transferToImageBitmap();
      self.postMessage({ type: 'frame', id: message.id, bitmap }, [bitmap]);
    }
  } catch (error) {
    self.postMessage({
      type: 'error',
      id: message.id,
      stage: message.type === 'init' ? 'mount' : message.type === 'render' ? 'renderFrame' : 'worker',
      message: error instanceof Error ? error.message : String(error),
      stack: error instanceof Error && error.stack ? String(error.stack).slice(0, 800) : '',
    });
  }
};
`;function dp(e){let t=URL.createObjectURL(new Blob([e],{type:`text/javascript`})),n=new Worker(t),r={onMessage:null,onError:null,postMessage(e,t){t&&t.length>0?n.postMessage(e,t):n.postMessage(e)},terminate(){try{n.terminate()}catch{}try{URL.revokeObjectURL(t)}catch{}}};return n.onmessage=e=>r.onMessage?.(e.data),n.onerror=e=>r.onError?.(e.message||`motion worker failed`),r}function fp(e,t,n,r,i,a,o){let s=Math.max(8,Math.min(r,i)*.08),c=Math.min(12,Math.max(3,Math.min(r,i)*.03));e.save(),e.beginPath(),typeof e.roundRect==`function`?e.roundRect(t,n,r,i,c):e.rect(t,n,r,i),e.fillStyle=`rgba(38, 12, 18, 0.82)`,e.fill(),e.strokeStyle=`rgba(255, 112, 132, 0.9)`,e.lineWidth=Math.max(1,Math.min(r,i)*.006),typeof e.setLineDash==`function`&&e.setLineDash([8,5]),e.stroke(),typeof e.setLineDash==`function`&&e.setLineDash([]);let l=Math.max(11,Math.min(22,Math.min(r,i)*.08)),u=Math.max(9,l*.62);e.textAlign=`left`,e.textBaseline=`top`,e.fillStyle=`rgba(255, 226, 231, 0.96)`,e.font=`600 ${l}px system-ui, -apple-system, "Segoe UI", sans-serif`;let d=`Motion 组件渲染失败`;e.measureText(d).width<r-s*2&&e.fillText(d,t+s,n+s),e.fillStyle=`rgba(255, 196, 205, 0.92)`,e.font=`${u}px system-ui, -apple-system, "Segoe UI", sans-serif`;let f=`${a} · ${o}`;if(e.measureText(f).width>r-s*2){for(;f.length>4&&e.measureText(`${f}…`).width>r-s*2;)f=f.slice(0,-2);f=`${f}…`}let p=l+s*.35;e.measureText(f).width<=r-s*2&&i>=s*2+p+u&&e.fillText(f,t+s,n+s+p),e.restore()}var pp=class{entries=new Map;async frame(e,t){if(!e||typeof document>`u`)return null;let n=this.entries.get(e);if(!n&&(n=this.open(e),this.entries.set(e,n),this.entries.size>8)){let t=this.entries.keys().next().value;t&&t!==e&&this.release(t)}let r=n,i=await r.ready;if(!i)return null;let a=async()=>this.grab(r,i,t),o=r.queue.then(a,a);return r.queue=o.then(()=>void 0,()=>void 0),o}open(e){let t=document.createElement(`video`);return t.muted=!0,t.playsInline=!0,t.preload=`auto`,t.setAttribute(`playsinline`,``),{video:t,ready:new Promise(n=>{let r=!1,i,a=e=>{r||(r=!0,i&&clearTimeout(i),t.removeEventListener(`loadeddata`,o),t.removeEventListener(`error`,s),n(e?t:null))},o=()=>a(!0),s=()=>a(!1);i=setTimeout(()=>a(!1),8e3),t.addEventListener(`loadeddata`,o),t.addEventListener(`error`,s),t.src=e;try{t.load()}catch{}}),queue:Promise.resolve(),canvas:null}}async grab(e,t,n){if(!t.videoWidth||!t.videoHeight)return null;let r=Number.isFinite(t.duration)?t.duration:0,i=Math.max(0,n);r>0&&(i=Math.min(i,Math.max(0,r-.001))),Math.abs(t.currentTime-i)>5e-4&&await new Promise(e=>{let n=!1,r,a=()=>{n||(n=!0,r&&clearTimeout(r),t.removeEventListener(`seeked`,a),t.removeEventListener(`error`,a),e())};r=setTimeout(a,3e3),t.addEventListener(`seeked`,a),t.addEventListener(`error`,a);try{t.currentTime=i}catch{a()}});let a=t.videoWidth,o=t.videoHeight;if(!a||!o)return null;e.canvas&&e.canvas.width===a&&e.canvas.height===o||(e.canvas=new OffscreenCanvas(a,o));let s=e.canvas.getContext(`2d`);if(!s)return null;s.clearRect(0,0,a,o),s.drawImage(t,0,0,a,o);try{return await createImageBitmap(e.canvas)}catch{return null}}release(e){let t=this.entries.get(e);if(t){this.entries.delete(e);try{t.video.pause(),t.video.removeAttribute(`src`),t.video.load()}catch{}}}dispose(){for(let e of[...this.entries.keys()])this.release(e)}},mp=class{options;entries=new Map;missingReported=new Set;videoFrames=new pp;constructor(e){this.options=e}frame(e,t){let n=e.componentId?.trim();if(!n)return Promise.resolve(null);let r=this.options.components[n];if(!r)return this.missingReported.has(n)||(this.missingReported.add(n),console.warn(`[motion] component is missing:`,n),this.options.onFailure?.({overlayId:e.id,componentId:n,message:`component "${n}" is missing`,kind:`missing-component`})),this.options.failurePlaceholder===!1?Promise.resolve(null):Promise.resolve({width:this.options.width,height:this.options.height,draw:(e,t,r,i,a)=>fp(e,t,r,i,a,n,`component "${n}" is missing`)});let i=JSON.stringify({componentId:n,params:e.params??{},seed:e.seed??0,width:this.options.width,height:this.options.height,assetBase:r.assetBase??null}),a=this.entries.get(e.id);(!a||a.key!==i||a.disposed)&&(this.drop(e.id),a=this.createEntry(e,r,i,n),this.entries.set(e.id,a));let o=a;return new Promise(r=>{let i=async()=>{if(o.disposed)r(null);else try{await o.ready;let e=await this.renderFrame(o,t);r({width:e.width,height:e.height,draw:(t,n,r,i,a)=>t.drawImage(e,n,r,i,a),release:()=>e.close()})}catch(t){let i=cp(t);if(i.kind===`disposed`){r(null);return}let a=!o.reported;if(o.reported=!0,a&&(console.warn(`[motion] frame failed:`,i.message),i.detail&&console.warn(`[motion] component error:`,i.detail),this.options.onFailure?.({overlayId:e.id,componentId:n,message:i.message,kind:i.kind,...i.stage?{stage:i.stage}:{},...i.detail?{detail:i.detail}:{}})),this.drop(e.id),this.options.failurePlaceholder===!1){r(null);return}r({width:this.options.width,height:this.options.height,draw:(e,t,r,a,o)=>fp(e,t,r,a,o,n,i.message)})}};o.chain=o.chain.then(i,i)})}prune(e){let t=new Set(e),n=0;for(let e of[...this.entries.keys()])t.has(e)||(this.drop(e),n+=1);return n}dispose(){for(let e of[...this.entries.keys()])this.drop(e);this.videoFrames.dispose()}createEntry(e,t,n,r){let i=[lp,`
`,t.manifest.three===!0&&t.threeCode?`${t.threeCode}
;
`:``,t.code,`
`,up].join(``),a=(this.options.createWorker??dp)(i),o=new Map,s,c,l=new Promise((e,t)=>{s=e,c=t}),u={worker:a,key:n,ready:l,failReady:c,readySettled:!1,chain:Promise.resolve(),seq:0,pending:o,disposed:!1,reported:!1};l.catch(()=>void 0);let d=e=>{u.readySettled||(u.readySettled=!0,u.failReady(e));for(let[t,n]of o)clearTimeout(n.timer),n.reject(e),o.delete(t)},f;return a.onMessage=e=>{let t=e;if(t.type===`video-frame-request`&&typeof t.id==`number`){let e=t.id,n=String(t.url??``),r=Number(t.time)||0;this.videoFrames.frame(n,r).then(t=>{try{t?a.postMessage({type:`video-frame`,id:e,bitmap:t},[t]):a.postMessage({type:`video-frame`,id:e,bitmap:null})}catch{try{t?.close()}catch{}}}).catch(()=>{try{a.postMessage({type:`video-frame`,id:e,bitmap:null})}catch{}})}else if(t.type===`ready`)clearTimeout(f),u.readySettled||(u.readySettled=!0,s());else if(t.type===`frame`&&typeof t.id==`number`&&t.bitmap){let e=o.get(t.id);if(!e){t.bitmap.close();return}clearTimeout(e.timer),o.delete(t.id),e.resolve(t.bitmap)}else if(t.type===`context-lost`)clearTimeout(f),d(new sp(`webgl context lost`,`context-lost`,`renderFrame`));else if(t.type===`error`){let e=t.stage??`worker`,n=new sp(t.message??`motion component failed`,`component-error`,e,t.stack||void 0);if(typeof t.id==`number`){let e=o.get(t.id);if(e){clearTimeout(e.timer),o.delete(t.id),e.reject(n);return}}clearTimeout(f),d(n)}},a.onError=e=>{clearTimeout(f);let t=e||void 0;d(new sp(t||`motion worker failed`,`worker-error`,`worker`,t))},(async()=>{let n=ti(t.manifest,e.params),i=(typeof n.fontFamily==`string`?pr(n.fontFamily):void 0)??t.manifest.fontFamily??`noto-sans-sc`,o=null,s=null,c=this.options.fontReader;if(c)try{let e=await ud(i,c);if(e.systemFamily)s=vr(e.systemFamily);else{if(!e.bytes||!e.coverage)throw Error(`Project font "${i}" has no readable font file`);let r=[];for(let e of t.manifest.contentParams){let t=n[e.key];if(typeof t==`string`)r.push(t);else if(Array.isArray(t))for(let e of t)typeof e==`string`&&r.push(e)}let a=[];for(let t of r)for(let n of Eu(e.coverage,t))a.includes(n)||a.push(n);if(a.length>0)throw Error(`Project font "${i}" has no glyph for ${ed(a)}`);let s=e.bytes.slice();o={family:_r(e.id),bytes:s.buffer}}}catch(t){if(!this.options.allowFontFallback)throw new sp(t instanceof Error?t.message:String(t),`component-error`,`mount`);let n=t instanceof Error?t.message:String(t);this.options.onFailure?.({overlayId:e.id,componentId:r,message:n,kind:`font-fallback`,stage:`mount`}),s=yr(i)}f=setTimeout(()=>{d(new sp(`motion mount timed out`,`mount-timeout`,`mount`))},this.options.initTimeoutMs??3e3),a.postMessage({type:`init`,width:this.options.width,height:this.options.height,params:n,seed:e.seed??0,assetBase:t.assetBase??null,...o?{font:o}:{},...s?{fontFamily:s}:{}},o?[o.bytes]:[])})().catch(e=>{clearTimeout(f),d(cp(e))}),u}renderFrame(e,t){return new Promise((n,r)=>{let i=e.seq+=1,a=setTimeout(()=>{e.pending.delete(i),r(new sp(`motion renderFrame timed out`,`render-timeout`,`renderFrame`))},this.options.frameTimeoutMs??1e3);e.pending.set(i,{resolve:n,reject:r,timer:a}),e.worker.postMessage({type:`render`,id:i,time:t})})}drop(e){let t=this.entries.get(e);if(t){this.entries.delete(e),t.disposed=!0;for(let e of t.pending.values())clearTimeout(e.timer),e.reject(new sp(`motion host disposed`,`disposed`));t.pending.clear();try{t.worker.terminate()}catch{}}}},hp=.05,gp=class{context;offset=0;startedAt=0;running=!1;limit=1/0;listeners=new Set;frame=0;constructor(e){this.context=e??new AudioContext}get time(){if(!this.running)return this.offset;let e=Math.max(0,this.context.currentTime-this.startedAt);return Math.min(this.limit,this.offset+e)}get playing(){return this.running}setLimit(e){this.limit=Math.max(.1,e)}contextTimeOf(e){return this.running?this.startedAt+(e-this.offset):this.context.currentTime}async play(e=0){this.running||(this.context.state===`suspended`&&await this.context.resume(),this.offset>=this.limit-1e-6&&(this.offset=0),this.startedAt=this.context.currentTime+Math.max(0,e),this.running=!0,this.emit(),this.tick())}pause(){this.running&&(this.offset=this.time,this.running=!1,cancelAnimationFrame(this.frame),this.emit())}seek(e){this.offset=Math.min(this.limit,Math.max(0,e)),this.startedAt=this.context.currentTime,this.emit()}subscribe(e){return this.listeners.add(e),e(this.time,this.running),()=>this.listeners.delete(e)}emit(){for(let e of this.listeners)e(this.time,this.running)}tick=()=>{this.running&&(this.time>=this.limit-1e-6?(this.offset=this.limit,this.running=!1,this.emit()):(this.emit(),this.frame=requestAnimationFrame(this.tick)))}},_p=.02,vp=.55,yp=.08,bp=e=>10**(e/20),xp=(e,t,n)=>Math.min(n,Math.max(t,e)),Sp=class{sampleRate;block;threshold=bp(-45);floor=bp(-18);gate=1;curve=[];blockIndex=-1;blockSum=0;blockCount=0;sumSq=0;rmsCount=0;constructor(e=48e3){this.sampleRate=Math.max(1,e),this.block=Math.max(1,Math.round(_p*this.sampleRate))}add(e,t=0){let n=e.reduce((e,t)=>Math.max(e,t.length),0);for(let r=0;r<n;r+=1){let n=t+r;if(n<0)continue;if(n%4==0)for(let t of e){let e=t[r]??0;this.sumSq+=e*e,this.rmsCount+=1}let i=Math.floor(n/this.block);if(i!==this.blockIndex){for(this.blockIndex>=0&&this.flushBlock();this.blockIndex<i-1;)this.blockIndex+=1,this.flushBlock();this.blockIndex=i}let a=0;for(let t of e){let e=Math.abs(t[r]??0);e>a&&(a=e)}this.blockSum+=a*a,this.blockCount+=1}}finish(){return this.blockCount>0&&this.flushBlock(),this.curve.length===0&&this.flushBlock(),{rms:this.rmsCount>0?Math.sqrt(this.sumSq/this.rmsCount):0,gate:Float32Array.from(this.curve)}}flushBlock(){let e=(this.blockCount>0?Math.sqrt(this.blockSum/this.blockCount):0)>=this.threshold?1:this.floor;this.gate+=(e-this.gate)*(e>this.gate?vp:yp),this.curve.push(this.gate),this.blockSum=0,this.blockCount=0}};function Cp(e){return[e.src,e.size??``,e.modified??``,e.etag??``,e.sampleRate,e.duration===void 0?``:Math.round(e.duration*1e3),e.channels??``].join(`|`)}function wp(e){return{size:e.headers.get(`content-length`),modified:e.headers.get(`last-modified`),etag:e.headers.get(`etag`)}}var Tp=32,Ep=new Map;function em(e){let t=Ep.get(e);if(t)return Ep.delete(e),Ep.set(e,t),t}function tm(e,t){for(Ep.delete(e),Ep.set(e,t);Ep.size>Tp;){let e=Ep.keys().next().value;if(e===void 0)break;Ep.delete(e)}}var nm=new Map,rm=.5,im=`const GATE_BLOCK_SECONDS = 0.02;
const THRESHOLD = 10 ** (-45 / 20);
const FLOOR = 10 ** (-18 / 20);
const ATTACK = 0.55;
const RELEASE = 0.08;
let meter = null;
function start(sampleRate) {
  const rate = Math.max(1, sampleRate || 48000);
  meter = { block: Math.max(1, Math.round(GATE_BLOCK_SECONDS * rate)), gate: 1, curve: [], blockIndex: -1, blockSum: 0, blockCount: 0, sumSq: 0, rmsCount: 0 };
}
function flush() {
  const m = meter;
  const rms = m.blockCount > 0 ? Math.sqrt(m.blockSum / m.blockCount) : 0;
  const target = rms >= THRESHOLD ? 1 : FLOOR;
  m.gate += (target - m.gate) * (target > m.gate ? ATTACK : RELEASE);
  m.curve.push(m.gate);
  m.blockSum = 0;
  m.blockCount = 0;
}
function add(channels, startFrame) {
  const m = meter;
  let frames = 0;
  for (const channel of channels) frames = Math.max(frames, channel.length);
  for (let index = 0; index < frames; index += 1) {
    const frame = startFrame + index;
    if (frame < 0) continue;
    if (frame % 4 === 0) {
      for (const channel of channels) {
        const value = channel[index] || 0;
        m.sumSq += value * value;
        m.rmsCount += 1;
      }
    }
    const blockIndex = Math.floor(frame / m.block);
    if (blockIndex !== m.blockIndex) {
      if (m.blockIndex >= 0) flush();
      while (m.blockIndex < blockIndex - 1) { m.blockIndex += 1; flush(); }
      m.blockIndex = blockIndex;
    }
    let peak = 0;
    for (const channel of channels) {
      const value = Math.abs(channel[index] || 0);
      if (value > peak) peak = value;
    }
    m.blockSum += peak * peak;
    m.blockCount += 1;
  }
}
self.onmessage = (event) => {
  const message = event.data;
  if (message.type === "start") { start(message.sampleRate); return; }
  if (message.type === "chunk") { add(message.channels, message.startFrame); return; }
  if (message.type === "finish") {
    const m = meter;
    if (m.blockCount > 0) flush();
    if (m.curve.length === 0) flush();
    const rms = m.rmsCount > 0 ? Math.sqrt(m.sumSq / m.rmsCount) : 0;
    const gate = Float32Array.from(m.curve);
    self.postMessage({ type: "result", rms, gate }, [gate.buffer]);
  }
};`;function am(e,t,n){let r=[];for(let i of e){let e=new Float32Array(n-t);for(let r=t;r<n;r+=1)e[r-t]=i[r]??0;r.push(e)}return r}async function om(){await new Promise(e=>setTimeout(e,0))}async function sm(e,t,n){if(typeof Worker>`u`||typeof Blob>`u`||typeof URL>`u`)return null;let r=URL.createObjectURL;if(typeof r!=`function`)return null;let i=``,a=null;try{i=r.call(URL,new Blob([im],{type:`text/javascript`})),a=new Worker(i)}catch{return i&&URL.revokeObjectURL(i),null}try{return await new Promise((r,i)=>{a.onmessage=e=>{let t=e.data;t?.type===`result`&&typeof t.rms==`number`&&t.gate&&r({rms:t.rms,gate:t.gate})},a.onerror=()=>i(Error(`mastering worker failed`)),a.postMessage({type:`start`,sampleRate:t});let o=e.reduce((e,t)=>Math.max(e,t.length),0);(async()=>{for(let t=0;t<o;t+=n){let r=Math.min(o,t+n),i=am(e,t,r);a.postMessage({type:`chunk`,channels:i,startFrame:t},i.map(e=>e.buffer)),await om()}a.postMessage({type:`finish`})})().catch(i)})}catch{return null}finally{a?.terminate(),URL.revokeObjectURL(i)}}async function cm(e,t,n){let r=new Sp(t),i=e.reduce((e,t)=>Math.max(e,t.length),0);for(let t=0;t<i;t+=n){let a=Math.min(i,t+n);r.add(am(e,t,a),t),await om()}return r.finish()}async function lm(e,t,n,r={}){let i=em(e);if(i)return i;let a=nm.get(e);if(a)return a;let o=Math.max(1,Math.round(Math.max(1,n)*(r.chunkSeconds??rm))),s=(async()=>{var i;let a=(r.useWorker===!1?null:await sm(t,n,o))??await cm(t,n,o),s={gain:(i=a.rms)>1e-6?xp(bp(-18)/i,bp(-12),bp(12)):1,gate:a.gate};return tm(e,s),s})();nm.set(e,s);try{return await s}finally{nm.delete(e)}}function um(e,t){if(e.length===0)return 1;let n=xp(t/_p,0,e.length-1),r=Math.floor(n),i=Math.min(e.length-1,r+1),a=n-r;return(e[r]??1)+((e[i]??1)-(e[r]??1))*a}function dm(e,t,n,r,i=50){let a=Math.max(2,Math.ceil(Math.max(0,r)*i)+1),o=n-t,s=new Float32Array(a);for(let n=0;n<a;n+=1){let r=n/(a-1);s[n]=um(e,t+o*r)}return s}var fm={threshold:0,knee:0,ratio:1,attack:.003,release:.25};function pm(e,t){let n=e.createBiquadFilter();n.type=`highpass`,n.Q.value=.707;let r=e.createBiquadFilter();r.type=`lowshelf`,r.frequency.value=ao.low;let i=e.createBiquadFilter();i.type=`peaking`,i.frequency.value=ao.mid,i.Q.value=ao.midQ;let a=e.createBiquadFilter();a.type=`highshelf`,a.frequency.value=ao.high;let o=e.createBiquadFilter();o.type=`lowpass`,o.Q.value=.707;let s=e.createDynamicsCompressor();n.connect(r),r.connect(i),i.connect(a),a.connect(o),o.connect(s);let c=t=>{let c=uo(t),l=e.sampleRate>0?e.sampleRate/2:2e4;n.frequency.value=c.highpass>0?Math.min(c.highpass,l):20,r.gain.value=c.bass,i.gain.value=c.mid,a.gain.value=c.treble,o.frequency.value=c.lowpass>0?Math.min(c.lowpass,l):Math.min(2e4,l),c.compress?(s.threshold.value=c.threshold,s.knee.value=ro.knee,s.ratio.value=c.ratio,s.attack.value=c.attack,s.release.value=c.release):(s.threshold.value=fm.threshold,s.knee.value=fm.knee,s.ratio.value=fm.ratio,s.attack.value=fm.attack,s.release.value=fm.release)};return c(t),{input:n,output:s,update:c}}var mm=/\.(png|jpe?g|webp|gif|avif|bmp|tiff?)$/i,hm=.2,gm=100,_m=(e,t)=>Math.min(t,Math.max(0,e));function vm(e,t,n,r){let i=n.duration,a=new Set([0,i]),o=e=>{e>0&&e<i&&a.add(e)},s=Math.max(0,n.fade?.fadeIn??0),c=Math.max(0,n.fade?.fadeOut??0);s>0&&s<i&&a.add(s),c>0&&i-c>0&&a.add(i-c);for(let e of n.automation??[])e.time>0&&e.time<i&&a.add(e.time);let l=Cl(t,n);l.fadeIn>0&&o(l.fadeIn),l.fadeOut>0&&o(i-l.fadeOut);let u=xl(t);u&&t.fade&&(t.fade.fadeIn>0&&o(u.start+t.fade.fadeIn-n.start),t.fade.fadeOut>0&&o(u.end-t.fade.fadeOut-n.start)),e.settings.masterFade&&(e.settings.masterFade.fadeIn>0&&o(e.settings.masterFade.fadeIn-n.start),e.settings.masterFade.fadeOut>0&&o(r-e.settings.masterFade.fadeOut-n.start));let d=[...a].sort((e,t)=>e-t),f=[],p=r=>El(e,t,n,n.start+r);for(let[e,t]of d.entries()){f.push({time:t,value:p(t)});let n=d[e+1];if(n!==void 0){let e=(t+n)/2;f.push({time:e,value:p(e)})}}return f}var ym=(e,t,n,r)=>`${n.muted?`m`:n.volume??1}|${n.fade?.fadeIn??0}|${n.fade?.fadeOut??0}|${JSON.stringify(n.automation??null)}|${JSON.stringify(n.audioTransition??null)}|${t.volume??1}|${JSON.stringify(t.fade??null)}|${JSON.stringify(e.settings.masterFade??null)}|${r}`,bm=e=>`${e.src}|${e.start}|${e.in}|${e.duration}|${mc(e)}|${e.audioEffect?.normalize===!0}|${e.audioEffect?.denoise===!0}`,xm=(e,t)=>e.kind===`audio`||!mm.test(t.src),Sm=class{clock;context;master;trackGains=new Map;active=new Map;buffers=new Map;decoding=new Map;mastered=new Map;sourceKeys=new Map;mastering=new Map;wantedMastering=new Set;doc=null;urlOf=()=>null;playing=!1;timer=null;lastScheduled=0;constructor(e){this.clock=e,this.context=e.context,this.master=this.context.createGain(),this.master.connect(this.context.destination)}apply(e,t){this.doc=e,this.urlOf=t;let n=this.itemsOf(e);this.wantedMastering.clear();for(let e of n.values())e.effect&&(e.effect.normalize===!0||e.effect.denoise===!0)&&this.wantedMastering.add(e.src);let r=new Set([...e.tracks.map(e=>e.id),`overlay`]);for(let t of e.tracks){let n=this.trackGain(t.id),r=xc(e,t);Math.abs(n.gain.value-+!!r)>1e-6&&this.ramp(n.gain,+!!r)}for(let[e,t]of this.trackGains)r.has(e)||(t.disconnect(),this.trackGains.delete(e));for(let e of n.values())mm.test(e.src)||this.ensureBuffer(e.src);for(let e of this.wantedMastering)this.buffers.has(e)&&!this.mastered.has(e)&&this.ensureMastering(e);let i=!1;for(let[e,t]of this.active){let r=n.get(e);!r||r.signature!==t.item.signature?(this.stop(t),this.active.delete(e),i=!0):(t.tone.update(r.effect),r.envelope!==t.item.envelope&&(t.item=r,this.writeEnvelope(t)))}i&&this.playing&&(this.lastScheduled=Math.min(this.lastScheduled,this.clock.time))}async prepare(){if(!this.doc)return;let e=this.clock.time,t=e+hm,n=[...this.itemsOf(this.doc).values()].filter(n=>n.start<=t&&n.start+n.duration>e),r=[];for(let e of n){if(this.buffers.has(e.src))continue;this.ensureBuffer(e.src);let t=this.decoding.get(e.src);t&&r.push(t)}r.length>0&&await Promise.all(r);let i=[];for(let e of n){if(!e.effect||e.effect.normalize!==!0&&e.effect.denoise!==!0||this.mastered.has(e.src))continue;let t=this.ensureMastering(e.src);t&&i.push(t)}i.length>0&&await Promise.all(i)}play(){this.playing||(this.playing=!0,this.lastScheduled=this.clock.time,this.tick(),this.timer=setInterval(()=>this.tick(),gm))}pause(){this.playing=!1,this.timer!==null&&(clearInterval(this.timer),this.timer=null),this.stopAll()}seek(e){this.lastScheduled=e,this.playing&&(this.stopAll(),this.tick())}setVolume(e){this.ramp(this.master.gain,Math.min(1,Math.max(0,e)))}dispose(){this.pause();for(let e of this.trackGains.values())e.disconnect();this.trackGains.clear(),this.buffers.clear(),this.decoding.clear(),this.mastered.clear(),this.sourceKeys.clear(),this.mastering.clear(),this.wantedMastering.clear(),this.master.disconnect()}tick=()=>{if(!this.playing||!this.clock.playing||!this.doc)return;let e=this.clock.time+hm;if(e<=this.lastScheduled)return;let t=!1;for(let n of this.itemsOf(this.doc).values()){if(this.active.has(n.key)||n.start>e||n.start+n.duration<=this.lastScheduled)continue;let r=this.bufferFor(n.src);r&&(n.effect&&(n.effect.normalize===!0||n.effect.denoise===!0)&&!this.mastered.has(n.src)?(this.ensureMastering(n.src),t=!0):this.schedule(n,r))}t||(this.lastScheduled=e)};schedule(e,t){let n=this.clock.time,r=_m(n-e.start,e.duration),i=e.duration-r;if(i<=0)return;let a=e.in+r*e.speed;if(a>=t.duration-1e-4)return;let o=this.context.createBufferSource();o.buffer=t,o.playbackRate.value=e.speed;let s=pm(this.context,e.effect),c=this.context.createGain();o.connect(s.input);let l=this.mastered.get(e.src),u=s.output,d,f;e.effect?.denoise===!0&&l&&(d=this.context.createGain(),u.connect(d),u=d),e.effect?.normalize===!0&&l&&(f=this.context.createGain(),f.gain.value=l.gain,u.connect(f),u=f),u.connect(c),c.connect(this.trackGain(e.trackId));let p=Math.min(i,(t.duration-a)/e.speed),m=this.clock.contextTimeOf(Math.max(n,e.start));o.start(m,a),o.stop(m+p),d&&l&&d.gain.setValueCurveAtTime(dm(l.gate,a,a+p*e.speed,p),m,p);let h={item:e,source:o,tone:s,gain:c,...d?{gate:d}:{},...f?{makeup:f}:{},start:e.start,offset:r};this.writeEnvelope(h),o.onended=()=>{this.active.get(e.key)===h&&(this.active.delete(e.key),this.release(h))},this.active.set(e.key,h)}writeEnvelope(e){let{item:t,gain:n}=e,r=this.clock.time,i=_m(r-t.start,t.duration),a=this.clock.contextTimeOf(Math.max(r,t.start));n.gain.cancelScheduledValues(a),n.gain.setValueAtTime(t.gainAt(i),a);for(let e of t.points)e.time<=i||n.gain.linearRampToValueAtTime(e.value,a+(e.time-i))}itemsOf(e){let t=new Map,n=yc(e);for(let r of e.tracks)for(let i of r.clips)xm(r,i)&&t.set(i.id,{key:i.id,trackId:r.id,src:i.src,start:i.start,duration:i.duration,in:i.in,speed:mc(i),effect:i.audioEffect,signature:bm(i),envelope:ym(e,r,i,n),points:vm(e,r,i,n),gainAt:t=>El(e,r,i,i.start+t)});for(let r of bc(e)){if(r.kind!==`media`||!r.src||mm.test(r.src))continue;let i=pi(r),a=r.start,o=r.duration,s=t=>Tl(e.settings,t,n),c=new Set([0,o]);if(e.settings.masterFade?.fadeIn){let t=e.settings.masterFade.fadeIn-a;t>0&&t<o&&c.add(t)}if(e.settings.masterFade?.fadeOut){let t=n-e.settings.masterFade.fadeOut-a;t>0&&t<o&&c.add(t)}let l=[...c].sort((e,t)=>e-t).map(e=>({time:e,value:i*s(a+e)}));t.set(`overlay:${r.id}`,{key:`overlay:${r.id}`,trackId:`overlay`,src:r.src,start:a,duration:o,in:r.in??0,speed:1,signature:`${r.src}|${a}|${r.in??0}|${o}|1`,envelope:`${i}|${JSON.stringify(e.settings.masterFade??null)}|${n}`,points:l,gainAt:e=>i*s(a+e)})}return t}trackGain(e){let t=this.trackGains.get(e);if(t)return t;let n=this.context.createGain();return n.connect(this.master),this.trackGains.set(e,n),n}ramp(e,t){let n=this.context.currentTime;e.cancelScheduledValues(n),e.setValueAtTime(e.value,n),e.linearRampToValueAtTime(t,n+.02)}bufferFor(e){return this.buffers.has(e)?this.buffers.get(e)??null:(this.ensureBuffer(e),null)}ensureBuffer(e){if(this.buffers.has(e)||this.decoding.has(e))return;let t=this.urlOf(e);if(!t){this.buffers.set(e,null);return}let n=fetch(t).then(e=>e.arrayBuffer().then(t=>({bytes:t,headers:wp(e)}))).then(({bytes:e,headers:t})=>this.context.decodeAudioData(e).then(e=>({buffer:e,headers:t}))).then(({buffer:t,headers:n})=>{let r=Cp({src:e,...n,sampleRate:t.sampleRate,duration:t.duration,channels:t.numberOfChannels});this.sourceKeys.set(e,r);let i=em(r);return i&&this.mastered.set(e,i),this.buffers.set(e,t),this.decoding.delete(e),this.wantedMastering.has(e)&&!this.mastered.has(e)&&this.ensureMastering(e),t}).catch(()=>(this.buffers.set(e,null),this.decoding.delete(e),null));this.decoding.set(e,n)}ensureMastering(e){if(this.mastered.has(e))return Promise.resolve(this.mastered.get(e)??null);let t=this.mastering.get(e);if(t)return t;let n=this.sourceKeys.get(e),r=this.buffers.get(e);if(!n||!r)return Promise.resolve(null);let i=lm(n,Array.from({length:r.numberOfChannels},(e,t)=>r.getChannelData(t)),r.sampleRate).then(t=>(this.mastered.set(e,t),this.mastering.delete(e),t)).catch(()=>(this.mastered.set(e,null),this.mastering.delete(e),null));return this.mastering.set(e,i),i}stop(e){e.source.onended=null;try{e.source.stop()}catch{}this.release(e)}release(e){e.source.disconnect(),e.tone.output.disconnect(),e.gate?.disconnect(),e.makeup?.disconnect(),e.gain.disconnect()}stopAll(){for(let e of this.active.values())this.stop(e);this.active.clear()}};function Cm(e,t,n,r,i){let[a,o]=_.useState(null),[s,c]=_.useState(!1),[l,u]=_.useState(``),[d,f]=_.useState(null),[p,m]=_.useState([]),[h,g]=_.useState(!1),v=_.useMemo(()=>e?lu(e,t||`timeline`):null,[e,t]),y=_.useMemo(()=>new gp,[]),b=_.useMemo(()=>new Sm(y),[y]),S=_.useRef(1/0),C=_.useRef(r);C.current=r;let w=_.useCallback(e=>{let t=Math.max(0,Math.min(S.current,Number.isFinite(e)?e:0));n.set(t),y.seek(t),b.seek(t)},[y,b,n]);_.useEffect(()=>y.subscribe((e,t)=>{n.set(e),t||i(!1)}),[y,n,i]),_.useEffect(()=>{if(!v)return;let e=yc(v);S.current=e,y.setLimit(e),n.get()>e+1e-6&&w(e)},[y,v,n,w]),_.useEffect(()=>{let e=t.trim();if(g(!1),!e){o(null);return}let n=!1;return x(`/api/timeline/preview?path=`+encodeURIComponent(e)).then(e=>{if(n)return;let t=String(e.url||``),r=/^(.*\/bundle\/)[^/]+$/.exec(t);if(r){let e=r[1],t=e.replace(/bundle\/$/,``);o({bundleBase:e,fontsBase:t+`fonts`})}else o({bundleBase:``,fontsBase:``});g(!0)}).catch(()=>{n||(o({bundleBase:``,fontsBase:``}),g(!0))}),()=>{n=!0}},[t]);let T=_.useCallback(e=>{let n=(e||``).trim();if(!n)return null;if(n.startsWith(`asset:`))return`/api/assets/`+encodeURIComponent(n.slice(6))+`/blob`;if(/^(https?:|data:|blob:)/i.test(n))return n;let r=`/api/media?path=`+encodeURIComponent(n)+`&timeline=`+encodeURIComponent(t.trim()),i=n.split(/[?#]/)[0]||``,a=/\.([A-Za-z0-9]+)$/.exec(i)?.[1]?.toLowerCase()||``;return/^(png|jpe?g|webp|gif|avif|bmp|tiff?|svg)$/.test(a)?r+`#vivat.`+a:r},[t]);_.useEffect(()=>{v&&b.apply(v,T)},[b,v,T]),_.useEffect(()=>{if(!r){b.pause(),y.pause();return}let e=!1;return(async()=>{try{if(await b.prepare(),e)return;if(await y.play(hp),e){C.current||y.pause();return}if(!y.playing)return;b.play()}catch{e?C.current||y.pause():i(!1)}})(),()=>{e=!0}},[b,y,r,i]),_.useEffect(()=>()=>b.dispose(),[b]);let E=_.useMemo(()=>({fontDirectory:a?.fontsBase??``,readFile:async e=>{let t=await fetch(e);if(!t.ok)throw Error(`font request failed: ${t.status}`);return new Uint8Array(await t.arrayBuffer())}}),[a]),D=_.useMemo(()=>v?pu(v):[],[v]),O=_.useRef(D);O.current=D;let k=_.useMemo(()=>D.filter(e=>(e.kind===`text`||e.kind===`caption`)&&(e.text??``).trim()).map(e=>`${e.style?.fontFamily??``} ${e.text??``}`).join(``),[D]);_.useEffect(()=>{if(!h){c(!1);return}let e=!1;return ld(O.current,E).then(()=>{e||(u(``),c(!0))}).catch(t=>{e||(c(!1),u(t instanceof Error?t.message:String(t)))}),()=>{e=!0}},[k,E,h]);let A=_.useCallback(e=>{if(s)try{return dd(e)}catch{}return yr(e)},[s]),j=_.useRef({}),M=_.useRef(new Map),N=_.useRef(null),P=_.useRef(0),ee=_.useRef(new Set),te=_.useCallback(e=>{m(t=>t.includes(e)?t:[...t.slice(-4),e])},[]),F=_.useCallback(async()=>{if(a?.bundleBase)try{let e=await fetch(a.bundleBase+`timeline-three.js`);return e.ok?await e.text():void 0}catch{}},[a]),ne=_.useCallback(async e=>{if(j.current[e])return;let t=M.current.get(e);if(t)return t;let n=(async()=>{let t=function(e){let t=op[e];return t?{manifest:t.manifest,code:t.code}:null}(e);if(t){let n=t.manifest.three?await F():void 0,r=a?.bundleBase||void 0;j.current[e]={...t,...r?{assetBase:r}:{},...n?{threeCode:n}:{}},P.current+=1}else if(a?.bundleBase)try{let t=e.split(`/`).map(encodeURIComponent).join(`/`),n=`${a.bundleBase}templates/${t}/`,[r,i]=await Promise.all([fetch(n+`component.json`),fetch(n+`component.js`)]);if(!r.ok||!i.ok)return;let o=wr(await r.json());if(!o.manifest)return;let s=o.manifest.three?await F():void 0;j.current[e]={manifest:o.manifest,code:await i.text(),assetBase:n,...s?{threeCode:s}:{}},P.current+=1}catch{}})();M.current.set(e,n);try{await n}finally{M.current.delete(e)}},[a,F]);return _.useEffect(()=>{j.current={},M.current.clear(),ee.current.clear(),P.current+=1},[t]),_.useEffect(()=>()=>{N.current?.host.dispose(),N.current=null},[]),{editDoc:v,urlOf:T,seek:w,motionOf:_.useCallback(async(e,t)=>{let n=e.componentId?.trim();if(!n||!v||(await ne(n),!j.current[n]))return null;let r=v.settings.width,i=v.settings.height,a=N.current;if(!a||a.width!==r||a.height!==i||a.version!==P.current){a?.host.dispose();let e=new mp({width:r,height:i,components:j.current,fontReader:E,allowFontFallback:!0,onFailure:({componentId:e,message:t,kind:n})=>{let r=`${e}:${n}:${t}`;ee.current.has(r)||(ee.current.add(r),te(n===`font-fallback`?`预览字体回退（${e}）：${t}`:`动效 ${e} 渲染失败：${t}`))}});N.current={host:e,width:r,height:i,version:P.current}}let o=N.current;return o?o.host.frame({id:e.id,componentId:e.componentId,params:e.params,seed:e.seed},t):null},[v,ne,E,te]),fontFamilyOf:A,fontWarning:l,renderError:d,setRenderError:f,warnings:p,dismissWarnings:_.useCallback(()=>m([]),[]),resourceReady:h}}function wm(e,t,n){let r=(e.x+e.width/2)*t,i=(e.y+e.height/2)*n,a=Math.max(2,e.width*t+e.expansion*2),o=Math.max(2,e.height*n+e.expansion*2);return{x:r-a/2,y:i-o/2,width:a,height:o}}function Tm(e,t,n){let r=wm(e,t,n);return(e.points?.length&&e.points.length>=3?e.points:Cc).map(e=>({x:r.x+e.x*r.width,y:r.y+e.y*r.height}))}function Em(e,t,n,r){let i=wm(t,n,r);e.beginPath(),t.shape===`ellipse`?(e.ellipse(i.x+i.width/2,i.y+i.height/2,i.width/2,i.height/2,0,0,Math.PI*2),e.closePath()):t.shape===`polygon`?(Tm(t,n,r).forEach((t,n)=>{n===0?e.moveTo(t.x,t.y):e.lineTo(t.x,t.y)}),e.closePath()):(e.rect(i.x,i.y,i.width,i.height),e.closePath())}function eh(e,t,n,r,i,a,o=1,s=!0,c=!0){let l=n.transform,u=l?.x??0,d=l?.y??0,f=l?.scale??1,p=l?.rotation??0,m=l?.radius??0;e.save(),e.globalAlpha=Math.min(1,Math.max(0,n.opacity??1))*Math.min(1,Math.max(0,o)),e.globalCompositeOperation=s?ai(n.blendMode):`source-over`;let h=c?to(Ea(n.effect)):`none`;h!==`none`&&(e.filter=h),e.translate(t.width/2+u*t.width,t.height/2+d*t.height),e.rotate(p*Math.PI/180),e.scale(f,f),l?.flipX&&e.scale(-1,1);let g=n.crop;if(g){let n=Math.max(1,r*g.w),o=Math.max(1,i*g.h),s=Math.min(t.width/n,t.height/o),c=n*s,l=o*s,u=r*s,d=i*s,f=-c/2,p=-l/2;m>0&&(th(e,f,p,c,l,Math.min(c,l)*m),e.clip());let h=(g.x+g.w/2-.5)*u,_=(g.y+g.h/2-.5)*d;a(-u/2-h,-d/2-_,u,d),e.restore();return}let _=Math.min(t.width/r,t.height/i),v=r*_,y=i*_,b=-v/2,x=-y/2;m>0&&(th(e,b,x,v,y,Math.min(v,y)*m),e.clip()),a(b,x,v,y),e.restore()}function th(e,t,n,r,i,a){let o=Math.max(0,Math.min(a,r/2,i/2));e.beginPath(),e.moveTo(t+o,n),e.lineTo(t+r-o,n),e.quadraticCurveTo(t+r,n,t+r,n+o),e.lineTo(t+r,n+i-o),e.quadraticCurveTo(t+r,n+i,t+r-o,n+i),e.lineTo(t+o,n+i),e.quadraticCurveTo(t,n+i,t,n+i-o),e.lineTo(t,n+o),e.quadraticCurveTo(t,n,t+o,n),e.closePath()}var nh=new Set(Array.from(`。，、！？；：,.!?;:)]}」』”’》】）》…％%`)),rh=new Set(Array.from(`（「『“‘《【([{`)),ih=/[A-Za-z0-9]/;function ah(e,t){if(t<=0||t>=e.length)return!0;let n=e[t-1],r=e[t];return!(r===` `||r===`	`||nh.has(r)||rh.has(n)||ih.test(n)&&ih.test(r))}function oh(e,t,n){let r=[],i=e.length,a=0;for(;a<i;){for(;a<i&&e[a]===` `;)a+=1;if(a>=i)break;if(n(e.slice(a).trimEnd())<=t){r.push(e.slice(a).trimEnd());break}let o=a,s=a,c=-1;for(;o<i&&!(n(e.slice(a,o+1).trimEnd())>t);){s=o+1;let t=o+1;t<i&&ah(e,t)&&(c=t),o+=1}if(s>=i){r.push(e.slice(a).trimEnd());break}let l=c>a?c:Math.max(a+1,s),u=e.slice(a,l).trimEnd();u&&r.push(u),a=l}return r.length>0?r:[``]}function sh(e,t,n){let r=oh(e,t,n),i=r.length;if(i<=1)return r;let a=0,o=t,s=r;for(let t=0;t<12;t+=1){let t=(a+o)/2;if(!(t>0))break;let r=oh(e,t,n);r.length<=i?(o=t,r.length===i&&(s=r)):a=t}return s}function ch(e,t,n){let r=[];for(let i of e.split(`
`))i.trim()?r.push(...sh(i,t,n)):r.push(``);return r.length>0?r:[``]}var lh=new WeakMap,uh=1,dh=new Map,fh=256;function ph(e,t,n,r,i){return JSON.stringify([function(e){let t=e,n=lh.get(t);return n===void 0&&(n=uh++,lh.set(t,n)),n}(e),t,n.fontSize,n.lineHeight,n.fontWeight,n.bold,n.italic,n.fontFamily,n.letterSpacing,!!(n.backgroundColor||n.backgroundGradient),n.backgroundPadding,r.width,r.height,i??null])}function mh(e,t,n,r,i){let a=ph(e,t,n,r,i),o=dh.get(a);if(o)return dh.delete(a),dh.set(a,o),o;let s=hh(e,t,n,r,i);for(dh.set(a,s);dh.size>fh;){let e=dh.keys().next().value;if(e===void 0)break;dh.delete(e)}return s}function hh(e,t,n,r,i){let a=Math.max(1,n.fontSize??48),o=Math.max(8,Math.round(a*.6)),s=e=>e*(n.lineHeight??1.3),c=n.fontWeight??(n.bold?700:400),l=n.letterSpacing??0,u=e=>`${n.italic?`italic `:``}${c} ${e}px ${n.fontFamily??yr()}`,d=e=>n.backgroundColor||n.backgroundGradient?n.backgroundPadding??Math.max(6,e*.3):0,f=n=>{let i=d(n),a=Math.max(10,r.width-i*2),o=Math.max(1,r.height-i*2);return e.font=u(n),(`letterSpacing`in e||l!==0)&&(e.letterSpacing=`${l}px`),{size:n,lines:ch(t,a,t=>e.measureText(t).width),lineHeight:s(n),padding:i,maxWidth:a,usableHeight:o}},p=e=>e.lines.length<=(i??1/0)&&e.lines.length*e.lineHeight<=e.usableHeight+.01,m=f(a),h;if(p(m))h=m;else{let t=f(o);if(o<a&&p(t)){let e=o,n=a,r=t;for(;n-e>1;){let t=Math.floor((e+n)/2),i=f(t);p(i)?(e=t,r=i):n=t}h=r}else{let n=Math.max(1,Math.floor(t.usableHeight/t.lineHeight)),r=t.lines;if(r.length>n){r=r.slice(0,n),e.font=u(o);let i=Array.from(r[r.length-1]??``);for(;i.length>1&&e.measureText(`${i.join(``)}…`).width>t.maxWidth;)i.pop();r[r.length-1]=`${i.join(``)}…`}h={...t,lines:r}}}return e.font=u(h.size),{fontSize:h.size,lineHeight:h.lineHeight,lines:h.lines,padding:h.padding,maxWidth:h.maxWidth}}function gh(e,t,n,r,i,a){if(typeof e.createLinearGradient!=`function`)return t.colors[0]??`#ffffff`;let o=(t.angle??180)*Math.PI/180,s=Math.sin(o),c=-Math.cos(o),l=n+i/2,u=r+a/2,d=(Math.abs(i*s)+Math.abs(a*c))/2,f=e.createLinearGradient(l-s*d,u-c*d,l+s*d,u+c*d),p=t.colors.length;return t.colors.forEach((e,n)=>{let r=t.stops?.[n]??(p>1?n/(p-1):0);f.addColorStop(Math.min(1,Math.max(0,r)),e)}),f}function _h(e,t,n,r,i){let{x:a,y:o,width:s,height:c,padding:l}=i,u=n.fontSize??48,d=(t.text??``).split(`
`).map(e=>Array.from(e)).filter(e=>e.length>0);if(d.length===0)return;let f=Math.max(...d.map(e=>e.length)),p=Math.max(.6,1+(n.letterSpacing??0)/u),m=Math.max(.8,n.lineHeight??1.3),h=Math.max(1,s-l*2),g=Math.max(1,c-l*2),_=Math.min(1,g/(u*f*p),h/(u*d.length*m)),v=Math.max(6,u*_),y=v*p,b=v*m,x=f*y,S=d.length*b,C=o+(c-x)/2,w=n.align===`left`?a+l:n.align===`right`?a+s-l-S:a+(s-S)/2,T=n.fontWeight??(n.bold?700:400);e.font=`${n.italic?`italic `:``}${T} ${v}px ${n.fontFamily??yr()}`;let E=e;if((`letterSpacing`in e||E.letterSpacing!==void 0)&&(E.letterSpacing=`0px`),e.textAlign=`center`,e.textBaseline=`middle`,n.backgroundColor||n.backgroundGradient){let t=n.backgroundFit===`box`,r=t?s:Math.min(s,S+l*2),i=x+l*2,u=t||n.align===`left`?a:n.align===`right`?a+s-r:a+(s-r)/2,d=o+(c-i)/2,f=n.backgroundRadius??Math.min(14,l);e.fillStyle=n.backgroundGradient?gh(e,n.backgroundGradient,u,d,r,i):n.backgroundColor??`transparent`,th(e,u,d,r,i,f),e.fill(),n.backgroundStroke&&(th(e,u,d,r,i,f),e.lineWidth=n.backgroundStroke.width,e.strokeStyle=n.backgroundStroke.color,e.stroke())}n.shadowColor&&(e.shadowColor=n.shadowColor,e.shadowBlur=n.shadowBlur??12,e.shadowOffsetX=n.shadowOffsetX??0,e.shadowOffsetY=n.shadowOffsetY??0);let D=n.gradient?gh(e,n.gradient,a,o,s,c):n.color??`#ffffff`,O=Math.max(0,Math.floor(r.visible)),k=n.underline?.width??Math.max(2,v*.08),A=n.underline?.offset??0;for(let t=0;t<d.length;t+=1){let r=d[t],i=Math.max(0,Math.min(r.length,O));if(O-=r.length,i<=0)continue;let a=w+S-(t+.5)*b;for(let t=0;t<i;t+=1){let i=r[t],o=C+t*y+v/2;n.strokeWidth&&(e.lineWidth=n.strokeWidth,e.strokeStyle=n.strokeColor??`#000000`,e.strokeText(i,a,o)),e.fillStyle=D,e.fillText(i,a,o)}if(n.underline){let t=a+v*.55+A,r=C+(y-v)/2,o=C+i*y-(y-v)/2;e.save(),e.shadowColor=`transparent`,e.beginPath(),e.moveTo(t,r),e.lineTo(t,o),e.lineWidth=k,e.strokeStyle=n.underline.color??n.color??`#ffffff`,e.stroke(),e.restore()}}}var vh=e=>{throw Error(`Timeline text cannot be drawn without a loaded project font${e?` ("${e}")`:``}; call ensureTimelineFonts and pass fontFamilyOf — system font fallback is disabled.`)},yh=class{maxEntries;maxPixels;entries=new Map;pixels=0;constructor(e,t){this.maxEntries=e,this.maxPixels=t}get(e){let t=this.entries.get(e);if(t)return this.entries.delete(e),this.entries.set(e,t),t}set(e,t){let n=this.entries.get(e);for(n&&(this.pixels-=n.width*n.height,this.entries.delete(e)),this.entries.set(e,t),this.pixels+=t.width*t.height;this.entries.size>this.maxEntries||this.pixels>this.maxPixels;){let e=this.entries.keys().next().value;if(e===void 0)break;let t=this.entries.get(e);this.entries.delete(e),this.pixels-=t.width*t.height}}clear(){this.entries.clear(),this.pixels=0}},bh=new yh(64,24e6),xh=new yh(64,8e6),Sh=new yh(32,16e6),Ch=null,wh=null;function Th(e,t){if(wh&&wh.width===e&&wh.height===t)return wh;let n=pg(e,t);if(!n)return null;let r=n.getContext(`2d`);return r?wh={width:e,height:t,canvas:n,ctx:r}:null}function Eh(e){let t=e.getTransform;if(typeof t!=`function`)return 1;try{let n=t.call(e);if(Number.isFinite(n.a)&&n.a===n.d&&n.a>0)return Math.min(3,Math.max(1,n.a))}catch{}return 1}function eg(e,t){let n=pg(e,t);if(!n)return null;let r=n.getContext(`2d`);return r?{canvas:n,ctx:r}:null}function tg(e,t,n,r,i,a,o){if(a.offsetX!==0||a.offsetY!==0||a.scale!==1||o!==0){let s=t+r/2,c=n+i/2;e.translate(s+a.offsetX*r,c+a.offsetY*i),o!==0&&e.rotate(o*Math.PI/180),a.scale!==1&&e.scale(a.scale,a.scale),e.translate(-s,-c)}}function ng(e){let t=e.shadowColor?(e.shadowBlur??12)*2+Math.max(Math.abs(e.shadowOffsetX??0),Math.abs(e.shadowOffsetY??0)):0,n=e.underline?(e.underline.width??8)+Math.abs(e.underline.offset??0):0;return Math.ceil(4+(e.strokeWidth??0)/2+(e.backgroundStroke?.width??0)/2+t+n)}function rg(e,t){let{overlay:n,style:r,animation:i,x:a,y:o,width:s,height:c,padding:l,vertical:u,layout:d}=t;if(u){_h(e,n,r,i,{x:a,y:o,width:s,height:c,padding:l});return}let f=d,p=r.fontWeight??(r.bold?700:400);e.font=`${r.italic?`italic `:``}${p} ${f.fontSize}px ${r.fontFamily??yr()}`,(`letterSpacing`in e||r.letterSpacing)&&(e.letterSpacing=`${r.letterSpacing??0}px`),e.textBaseline=`top`,e.textAlign=r.align;let m=Math.max(0,Math.floor(i.visible)),h=f.lines.map(e=>{if(m<=0)return``;let t=Array.from(e),n=t.slice(0,m).join(``);return m-=t.length,n}),g=f.lineHeight,_=Math.max(g,f.lines.length*g),v=Math.min(f.maxWidth,Math.max(0,...h.map(t=>e.measureText(t).width))),y=o+(c-_)/2,b=r.align===`left`?a+l:r.align===`right`?a+s-l:a+s/2;if(r.backgroundColor||r.backgroundGradient){let t=r.backgroundFit===`box`,n=t?s:Math.min(s,v+l*2),i=_+l*2,u=t||r.align===`left`?a:r.align===`right`?a+s-n:a+(s-n)/2,d=o+(c-i)/2,f=r.backgroundRadius??Math.min(14,l);e.fillStyle=r.backgroundGradient?gh(e,r.backgroundGradient,u,d,n,i):r.backgroundColor??`transparent`,th(e,u,d,n,i,f),e.fill(),r.backgroundStroke&&(th(e,u,d,n,i,f),e.lineWidth=r.backgroundStroke.width,e.strokeStyle=r.backgroundStroke.color,e.stroke())}r.shadowColor&&(e.shadowColor=r.shadowColor,e.shadowBlur=r.shadowBlur??12,e.shadowOffsetX=r.shadowOffsetX??0,e.shadowOffsetY=r.shadowOffsetY??0);let x=r.gradient?gh(e,r.gradient,a,o,s,c):r.color;h.forEach((t,n)=>{let i=y+n*g;if(r.strokeWidth&&(e.lineWidth=r.strokeWidth,e.strokeStyle=r.strokeColor??`#000000`,e.strokeText(t,b,i)),e.fillStyle=x,e.fillText(t,b,i),r.underline&&t){let n=e.measureText(t).width,a=r.underline.width??Math.max(2,f.fontSize*.08),o=r.align===`left`?b:r.align===`right`?b-n:b-n/2,s=i+f.fontSize+(r.underline.offset??0);e.save(),e.shadowColor=`transparent`,e.beginPath(),e.moveTo(o,s),e.lineTo(o+n,s),e.lineWidth=a,e.strokeStyle=r.underline.color??r.color,e.stroke(),e.restore()}})}function ig(e,t,n,r,i=vh,a=``){let o=fi(t),s={fontSize:48,color:`#ffffff`,align:`center`,lineHeight:1.3,...(t.preset?ci[t.preset]:void 0)?.style,...t.style},c={...s,fontFamily:i(s.fontFamily)},l=yi(t,r),u=o.x*n.width,d=o.y*n.height,f=o.w*n.width,p=o.h*n.height,m=c.typesetting===`vertical`,h=t.kind===`caption`||t.preset===`subtitle`?2:void 0,g=t.text??``,_=(t.opacity??1)*l.opacity,v=(c.rotate??0)+l.rotate;if(l.visible>=g.length){let r=Eh(e),i=ng(c),s=JSON.stringify([g,c,o.x,o.y,o.w,o.h,n.width,n.height,h??null,r,a]),y=bh.get(s);if(!y){let n=Math.ceil((f+i*2)*r),a=Math.ceil((p+i*2)*r);if(n>0&&a>0&&n<=8192&&a<=8192){let o=eg(n,a);if(o){let u=m?null:mh(e,g,c,{width:f,height:p},h),d=u?u.padding:Math.max(8,Math.min(f,p)*.06);o.ctx.save(),o.ctx.scale(r,r),rg(o.ctx,{overlay:t,style:c,animation:l,x:i,y:i,width:f,height:p,padding:d,vertical:m,layout:u}),o.ctx.restore(),y={canvas:o.canvas,width:n,height:a},bh.set(s,y)}}}if(y){e.save(),e.globalAlpha=_,e.globalCompositeOperation=ai(t.blendMode),tg(e,u,d,f,p,l,v),e.drawImage(y.canvas,u-i,d-i,f+i*2,p+i*2),e.restore();return}}let y=m?null:mh(e,g,c,{width:f,height:p},h),b=y?y.padding:Math.max(8,Math.min(f,p)*.06);e.save(),e.globalAlpha=_,e.globalCompositeOperation=ai(t.blendMode),tg(e,u,d,f,p,l,v),rg(e,{overlay:t,style:c,animation:l,x:u,y:d,width:f,height:p,padding:b,vertical:m,layout:y}),e.restore()}function ag(e,t,n,r,i,a){let o=t.shape??`rect`,s=t.stroke,c=!!(t.gradient||t.fill),l=t.gradient?gh(e,t.gradient,n,r,i,a):t.fill??`#ffffff`;if(o===`rect`||o===`ellipse`)o===`ellipse`?(e.beginPath(),e.ellipse(n+i/2,r+a/2,i/2,a/2,0,0,Math.PI*2),e.closePath()):th(e,n,r,i,a,(t.radius??0)*Math.min(i,a)),(c||!s)&&(e.fillStyle=l,e.fill()),s&&(e.lineWidth=s.width,e.strokeStyle=s.color,e.stroke());else{let c=r+a/2,l=n,u=n+i,d=s?.width??Math.max(2,Math.min(i,a)*.06),f=s?.color??t.fill??`#ffffff`;if(e.beginPath(),e.moveTo(l,c),e.lineTo(u,c),o===`arrow`){let t=Math.min(Math.max(6,d*4),a/2,i/2);e.moveTo(u,c),e.lineTo(u-t,c-t*.7),e.moveTo(u,c),e.lineTo(u-t,c+t*.7)}e.lineWidth=d,e.strokeStyle=f,e.stroke()}}function og(e,t,n,r=0){let i=t.box??{x:.1,y:.3,w:.8,h:.4},a=i.x*n.width,o=i.y*n.height,s=i.w*n.width,c=i.h*n.height,l=yi(t,r),u=(t.opacity??1)*l.opacity;if(!(u>0)||!(s>0)||!(c>0))return;let d=t.shape??`rect`,f=(t.rotate??0)+l.rotate,p=Eh(e),m=d===`rect`||d===`ellipse`?t.stroke?.width??0:t.stroke?.width??Math.max(2,Math.min(s,c)*.06),h=Math.ceil(2+m/2),g=JSON.stringify([d,i.x,i.y,i.w,i.h,n.width,n.height,t.fill??null,t.gradient??null,t.stroke??null,t.radius??null,p]),_=xh.get(g);if(!_){let e=Math.ceil((s+h*2)*p),n=Math.ceil((c+h*2)*p);if(e>0&&n>0&&e<=8192&&n<=8192){let r=eg(e,n);r&&(r.ctx.save(),r.ctx.scale(p,p),ag(r.ctx,t,h,h,s,c),r.ctx.restore(),_={canvas:r.canvas,width:e,height:n},xh.set(g,_))}}_?(e.save(),e.globalAlpha=Math.min(1,Math.max(0,u)),e.globalCompositeOperation=ai(t.blendMode),tg(e,a,o,s,c,l,f),e.drawImage(_.canvas,a-h,o-h,s+h*2,c+h*2),e.restore()):(e.save(),e.globalAlpha=Math.min(1,Math.max(0,u)),e.globalCompositeOperation=ai(t.blendMode),tg(e,a,o,s,c,l,f),ag(e,t,a,o,s,c),e.restore())}function sg(e,t,n,r,i=0){let a=fi(t),o=a.x*n.width,s=a.y*n.height,c=a.w*n.width,l=a.h*n.height,u=yi(t,i),d=Math.min(c/r.width,l/r.height),f=r.width*d,p=r.height*d,m=t.frame,h=m?.radius?Math.min(c,l)*m.radius:0,g=Math.min(1,Math.max(0,(t.opacity??1)*u.opacity));if(!(g>0))return;let _=o+c/2,v=s+l/2,y=()=>{(u.offsetX!==0||u.offsetY!==0||u.scale!==1||u.rotate!==0)&&(e.translate(_+u.offsetX*c,v+u.offsetY*l),u.rotate!==0&&e.rotate(u.rotate*Math.PI/180),u.scale!==1&&e.scale(u.scale,u.scale),e.translate(-_,-v))};if(e.save(),e.globalAlpha=g,e.globalCompositeOperation=ai(t.blendMode),y(),m&&(th(e,o,s,c,l,h),e.fillStyle=`#000000`,e.fill(),th(e,o,s,c,l,h),e.clip()),r.draw(e,o+(c-f)/2,s+(l-p)/2,f,p),e.restore(),m&&m.width>0){let n=Math.min(m.width/2,c/2,l/2);e.save(),e.globalAlpha=g,e.globalCompositeOperation=ai(t.blendMode),y(),e.strokeStyle=m.color,e.lineWidth=m.width,th(e,o+n,s+n,Math.max(1,c-n*2),Math.max(1,l-n*2),Math.max(0,h-n)),e.stroke(),e.restore()}}function cg(e,t){let n=null;for(let r of e)r.kind===`audio`||r.hidden||t<r.start||t>=r.start+r.duration||(!n||r.start>=n.start)&&(n=r);return n}function lg(e){let t=new Map;for(let n of e){if(n.kind===`audio`||n.hidden)continue;let e=t.get(n.track)??[];e.push(n),t.set(n.track,e)}for(let e of t.values())e.sort((e,t)=>e.start-t.start);return t}var ug=(e,t)=>Math.min(Math.max(0,t),Math.max(0,e.duration-.001));function dg(e,t){let n=e.find(e=>t>=e.start&&t<e.start+e.duration);if(!n)return null;let r=e.find(e=>Math.abs(e.start-(n.start+n.duration))<1e-6),i=e.find(e=>Math.abs(e.start+e.duration-n.start)<1e-6);if(r?.transition){let e=r.transition.duration/2,i=n.start+n.duration;if(t>=i-e)return{kind:r.transition.kind,progress:Math.min(1,Math.max(0,(t-(i-e))/r.transition.duration)),from:{clip:n,local:ug(n,t-n.start)},to:{clip:r,local:ug(r,t-r.start)}}}if(n.transition&&i){let e=n.transition.duration/2;if(t<n.start+e)return{kind:n.transition.kind,progress:Math.min(1,Math.max(0,(t-(n.start-e))/n.transition.duration)),from:{clip:i,local:ug(i,t-i.start)},to:{clip:n,local:ug(n,t-n.start)}}}return null}var fg=e=>typeof e?.then==`function`;function pg(e,t){if(typeof OffscreenCanvas<`u`)try{return new OffscreenCanvas(e,t)}catch{return null}if(typeof document<`u`){let n=document.createElement(`canvas`);return n.width=e,n.height=t,n}return null}function mg(e,t){if(Ch&&Ch.width===e&&Ch.height===t)return Ch;let n=pg(e,t),r=pg(e,t);if(!n||!r)return null;let i=n.getContext(`2d`,{willReadFrequently:!0}),a=r.getContext(`2d`);return!i||!a?null:Ch={width:e,height:t,layer:n,layerCtx:i,mask:r,maskCtx:a}}function hg(e,t,n,r){e.save(),e.clearRect(0,0,n,r),e.fillStyle=`#ffffff`,e.filter=`none`;let i=!0;for(let a of t){let t=Math.min(1,Math.max(0,Number.isFinite(a.opacity)?a.opacity:1));if(t<=0)continue;let o=a.combine??(a.inverted?`subtract`:`add`);i&&o!==`add`&&(e.globalAlpha=1,e.globalCompositeOperation=`source-over`,e.fillRect(0,0,n,r)),i=!1,e.globalAlpha=t,e.globalCompositeOperation=o===`subtract`?`destination-out`:o===`intersect`?`destination-in`:`source-over`,e.filter=a.feather>0?`blur(${a.feather}px)`:`none`,Em(e,a,n,r),e.fill()}e.restore()}function gg(e,t,n,r,i=!0){let a=mg(n,r);if(!a)return!1;if(i){let i=JSON.stringify([n,r,t]),a=Sh.get(i);if(!a){let e=eg(n,r);if(!e)return!1;hg(e.ctx,t,n,r),a={canvas:e.canvas,width:n,height:r},Sh.set(i,a)}return e.save(),e.globalCompositeOperation=`destination-in`,e.filter=`none`,e.drawImage(a.canvas,0,0),e.restore(),!0}return hg(a.maskCtx,t,n,r),e.save(),e.globalCompositeOperation=`destination-in`,e.filter=`none`,e.drawImage(a.mask,0,0),e.restore(),!0}function _g(e,t,n,r,i){if(!t&&!n)return;let a=t?fa(t):null,o=n?va(n):null;if(!a&&!o)return;let s=e;if(typeof s.getImageData!=`function`||typeof s.putImageData!=`function`)return;let c=s.getImageData(0,0,r,i);a&&pa(c.data,a,r,i),o&&ba(c.data,r,i,o),s.putImageData(c,0,0)}function vg(e,t,n,r){if(t===`none`)return;let{layerCtx:i,mask:a,maskCtx:o}=e;o.save(),o.globalAlpha=1,o.globalCompositeOperation=`source-over`,o.clearRect(0,0,n,r),o.filter=t,o.drawImage(i.canvas,0,0),o.restore(),i.save(),i.globalAlpha=1,i.globalCompositeOperation=`source-over`,i.filter=`none`,i.clearRect(0,0,n,r),i.drawImage(a,0,0),i.restore()}var yg=!1;function bg(){yg||(yg=!0,console.warn(`[timeline] pixel looks skipped: this host has no scratch canvas for clip layers`))}function xg(e,t,n,r){if(t.length===0)return;let i=mg(n,r);if(!i)return;let{mask:a,maskCtx:o}=i;for(let i of t){let t=Math.max(0,Math.min(n-1,i.x*n)),s=Math.max(0,Math.min(r-1,i.y*r)),c=Math.max(1,Math.min(n-t,i.w*n)),l=Math.max(1,Math.min(r-s,i.h*r));if(o.save(),o.globalCompositeOperation=`source-over`,o.globalAlpha=1,o.clearRect(0,0,n,r),i.mode===`mosaic`){let n=Math.max(2,Math.min(64,i.strength)),r=Math.max(1,Math.floor(c/n)),u=Math.max(1,Math.floor(l/n));o.imageSmoothingEnabled=!0,o.drawImage(e.canvas,t,s,c,l,0,0,r,u),e.save(),e.beginPath(),e.rect(t,s,c,l),e.clip(),e.imageSmoothingEnabled=!1,e.drawImage(a,0,0,r,u,t,s,c,l),e.imageSmoothingEnabled=!0,e.restore()}else o.filter=`blur(${Math.max(1,Math.min(60,i.strength))}px)`,o.drawImage(e.canvas,0,0),e.save(),e.beginPath(),e.rect(t,s,c,l),e.clip(),e.filter=`none`,e.drawImage(a,0,0),e.restore();o.restore()}}async function Sg(e){let{ctx:t,canvas:n,overlays:r,time:i,motionOf:a}=e,o=e.bufferMotion!==!1&&a&&typeof t.drawImage==`function`&&bi(r,i).some(e=>e.kind===`motion`)?Th(n.width,n.height):null;o?(o.ctx.clearRect(0,0,n.width,n.height),await Cg(o.ctx,e),t.save(),t.globalAlpha=1,t.filter=`none`,t.globalCompositeOperation=`source-over`,t.drawImage(o.canvas,0,0),t.restore()):await Cg(t,e)}async function Cg(e,t){let{canvas:n,clips:r,overlays:i,time:a,pictureOf:o,overlayPictureOf:s,motionOf:c,fontFamilyOf:l,fontVersion:u}=t;e.save(),e.globalAlpha=1,e.filter=`none`,t.background===`transparent`?e.clearRect(0,0,n.width,n.height):(e.fillStyle=`#000`,e.fillRect(0,0,n.width,n.height)),e.restore();let d=lg(r),f=async(t,r,i)=>{let a=o(t,r),s=fg(a)?await a:a;if(!s)return;let c=eu(t,r),l={...t,transform:c.transform,opacity:c.opacity},u=(e,t=!0,r=!0)=>eh(e,n,l,s.width,s.height,(t,n,r,i)=>s.draw(e,t,n,r,i),i,t,r),d=(t.masks??[]).map(e=>nl(e,r)),f=(t.masks??[]).some(e=>(e.keyframes?.length??0)>0),p=t.effect?.regions??[],m=t.effect?.key,h=t.effect?.outline;if(d.length===0&&p.length===0&&!m&&!h)u(e);else{let r=mg(n.width,n.height);if(!r)bg(),u(e);else{let i=to(Ea(t.effect)),a=!!m&&i!==`none`;r.layerCtx.clearRect(0,0,n.width,n.height),u(r.layerCtx,!1,!a),a?(_g(r.layerCtx,m,void 0,n.width,n.height),vg(r,i,n.width,n.height),_g(r.layerCtx,void 0,h,n.width,n.height)):_g(r.layerCtx,m,h,n.width,n.height),xg(r.layerCtx,p,n.width,n.height),d.length===0||gg(r.layerCtx,d,n.width,n.height,!f)?(e.save(),e.globalAlpha=1,e.filter=`none`,e.globalCompositeOperation=ai(t.blendMode),e.drawImage(r.layer,0,0),e.restore()):(bg(),u(e))}}s.release?.()},p=async t=>{if(ac(t.kind)){await f(t.from.clip,t.from.local,1);let r=oc(t.kind,t.progress);e.save(),r.wipe<1&&(e.beginPath(),e.rect(0,0,n.width*r.wipe,n.height),e.clip()),r.slide>0&&e.translate(n.width*r.slide,0),r.scale!==1&&(e.translate(n.width/2,n.height/2),e.scale(r.scale,r.scale),e.translate(-n.width/2,-n.height/2)),await f(t.to.clip,t.to.local,r.opacity),e.restore()}else{let r=t.progress<.5?t.from:t.to;await f(r.clip,r.local,1);let i=1-Math.abs(t.progress*2-1);e.save(),e.globalAlpha=i,e.fillStyle=t.kind===`dip-black`?`#000000`:`#ffffff`,e.fillRect(0,0,n.width,n.height),e.restore()}},m=[...d.keys()].sort((e,t)=>e-t);for(let e of m){let t=d.get(e),n=dg(t,a);if(n){await p(n);continue}let r=cg(t,a);r&&await f(r,a-r.start,1)}for(let t of bi(i,a)){let r=a-t.start;if(si(t)){ig(e,t,n,r,l,u===void 0?``:String(u));continue}if(t.kind===`shape`){og(e,t,n,r);continue}if(t.kind===`motion`){if(!c)continue;let i=c(t,(t.in??0)+r),a=fg(i)?await i:i;if(!a)continue;sg(e,t,n,a,r),a.release?.();continue}let i=s(t,r),o=fg(i)?await i:i;o&&(sg(e,t,n,o,r),o.release?.())}}var wg=.04,Tg=.25,Eg=class{host;onReady;videos=new Map;images=new Map;used=new Set;pendingSeeks=new Map;seekRaf=null;readyRaf=null;playing=!1;constructor(e,t=()=>void 0){this.host=e,this.onReady=t}setPlaying(e){let t=this.playing;if(this.playing=e,e&&!t&&this.cancelPendingSeeks(),!e)for(let e of this.videos.values())e.paused||e.pause()}aspectOf(e){let t=this.videos.get(e);if(t&&t.videoWidth>0&&t.videoHeight>0)return t.videoWidth/t.videoHeight;let n=this.images.get(e);return n&&n.naturalWidth>0&&n.naturalHeight>0?n.naturalWidth/n.naturalHeight:null}picture(e,t,n){if(this.used.add(n),du(n))return this.still(n);let r=this.video(n);if(!r.videoWidth||!r.videoHeight)return null;let i=mc(e);r.playbackRate!==i&&(r.playbackRate=i);let a=Math.max(0,hc(e,t));return this.playing?(Math.abs(r.currentTime-a)>Tg&&(r.currentTime=a),r.paused&&r.play().catch(()=>void 0)):(r.paused||r.pause(),this.requestSeek(r,a)),{width:r.videoWidth,height:r.videoHeight,draw:(e,t,n,i,a)=>e.drawImage(r,t,n,i,a)}}overlayPicture(e,t,n){if(this.used.add(n),du(n))return this.still(n);let r=this.video(n);if(!r.videoWidth||!r.videoHeight)return null;let i=Math.max(0,(e.in??0)+t);return this.playing?(Math.abs(r.currentTime-i)>Tg&&(r.currentTime=i),r.paused&&r.play().catch(()=>void 0)):(r.paused||r.pause(),this.requestSeek(r,i)),{width:r.videoWidth,height:r.videoHeight,draw:(e,t,n,i,a)=>e.drawImage(r,t,n,i,a)}}requestSeek(e,t){Math.abs(e.currentTime-t)<=wg?this.pendingSeeks.delete(e):(this.pendingSeeks.set(e,t),this.seekRaf===null&&(this.seekRaf=requestAnimationFrame(()=>this.flushSeeks())))}flushSeeks(){this.seekRaf=null;for(let[e,t]of[...this.pendingSeeks])e.seeking||(this.pendingSeeks.delete(e),Math.abs(e.currentTime-t)<=wg||(e.currentTime=t))}cancelPendingSeeks(){this.seekRaf!==null&&cancelAnimationFrame(this.seekRaf),this.seekRaf=null,this.pendingSeeks.clear()}finish(){for(let[e,t]of this.videos)!this.used.has(e)&&!t.paused&&t.pause();this.used.clear()}dispose(){this.cancelPendingSeeks(),this.readyRaf!==null&&cancelAnimationFrame(this.readyRaf),this.readyRaf=null;for(let e of this.videos.values())e.pause(),e.remove();for(let e of this.images.values())e.remove();this.videos.clear(),this.images.clear(),this.used.clear()}still(e){let t=this.image(e);return!t.complete||t.naturalWidth===0?null:{width:t.naturalWidth,height:t.naturalHeight,draw:(e,n,r,i,a)=>e.drawImage(t,n,r,i,a)}}video(e){let t=this.videos.get(e);if(t)return t;let n=document.createElement(`video`);return n.src=e,n.muted=!0,n.playsInline=!0,n.preload=`auto`,n.crossOrigin=`anonymous`,n.preservesPitch=!1,n.style.cssText=`position:absolute;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none`,n.addEventListener(`loadeddata`,()=>this.notifyReady()),n.addEventListener(`seeked`,()=>this.notifyReady()),this.host.appendChild(n),this.videos.set(e,n),n}image(e){let t=this.images.get(e);if(t)return t;let n=document.createElement(`img`);return n.src=e,n.style.cssText=`position:absolute;left:0;top:0;width:1px;height:1px;opacity:0`,n.addEventListener(`load`,()=>this.notifyReady()),this.host.appendChild(n),this.images.set(e,n),n}notifyReady(){this.readyRaf===null&&(this.readyRaf=requestAnimationFrame(()=>{this.readyRaf=null,this.onReady()}))}},e_=.02,t_=e=>Math.min(1,Math.max(0,e)),n_={x:[],y:[]};function r_(e,t,n){let r=null;for(let i of t){let t=Math.abs(i-e);t>n||(r===null||t<Math.abs(i-r))&&(r=i)}return r}function i_(e,t){return{x:e!==null&&e>.005&&e<.995?[e]:[],y:t!==null&&t>.005&&t<.995?[t]:[]}}function a_(e,t,n,r){let i=(e,t,n,r)=>{let i=[e,e+t/2,e+t],a=null;for(let e of n)for(let t of i){let n=e-t;Math.abs(n)<=r&&(!a||Math.abs(n)<Math.abs(a.delta))&&(a={delta:n,line:e})}return a},a=i(e.x,e.w,t.x,n),o=i(e.y,e.h,t.y,r);return{box:{x:Math.min(Math.max(0,1-e.w),Math.max(0,e.x+(a?.delta??0))),y:Math.min(Math.max(0,1-e.h),Math.max(0,e.y+(o?.delta??0))),w:e.w,h:e.h},guides:i_(a?.line??null,o?.line??null)}}function o_(e,t,n,r,i,a){let o={...e},s=null,c=null,l=t.includes(`e`)||t.includes(`w`),u=t.includes(`n`)||t.includes(`s`);if(n!==void 0&&n>0){let e=n,d=n=>{if(n<.02)return null;let r=n/e;if(r<.02)return null;let i=t.includes(`w`)?o.x+o.w-n:o.x,a=t.includes(`n`)?o.y+o.h-r:o.y;return i<-1e-9||a<-1e-9||i+n>1+1e-9||a+r>1+1e-9?null:{x:i,y:a,w:n,h:r}},f=t=>t<.02?null:d(t*e),p=l?r_(t.includes(`e`)?o.x+o.w:o.x,r.x,i):null,m=u?r_(t.includes(`s`)?o.y+o.h:o.y,r.y,a):null,h=t.includes(`e`)?o.x+o.w:o.x,g=t.includes(`s`)?o.y+o.h:o.y,_=[];if(p!==null){let e=d(t.includes(`e`)?p-o.x:o.x+o.w-p);e&&_.push({box:e,distance:Math.abs(p-h),guideX:p,guideY:null})}if(m!==null){let e=f(t.includes(`s`)?m-o.y:o.y+o.h-m);e&&_.push({box:e,distance:Math.abs(m-g),guideX:null,guideY:m})}_.sort((e,t)=>e.distance-t.distance);let v=_[0];return v&&(o=v.box,s=v.guideX,c=v.guideY),{box:o,guides:i_(s,c)}}if(t.includes(`w`)){let e=o.x+o.w,t=r_(o.x,r.x,i);t!==null&&t>=0&&e-t>=.02&&(o={...o,x:t,w:e-t},s=t)}else if(t.includes(`e`)){let e=r_(o.x+o.w,r.x,i);e!==null&&e<=1&&e-o.x>=.02&&(o={...o,w:e-o.x},s=e)}if(t.includes(`n`)){let e=o.y+o.h,t=r_(o.y,r.y,a);t!==null&&t>=0&&e-t>=.02&&(o={...o,y:t,h:e-t},c=t)}else if(t.includes(`s`)){let e=r_(o.y+o.h,r.y,a);e!==null&&e<=1&&e-o.y>=.02&&(o={...o,h:e-o.y},c=e)}return{box:o,guides:i_(s,c)}}function s_(e,t){return e.x.length===t.x.length&&e.y.length===t.y.length&&e.x.every((e,n)=>e===t.x[n])&&e.y.every((e,n)=>e===t.y[n])}function c_(e,t,n,r,i){if(e===`move`){let e=Math.max(0,1-t.w),i=Math.max(0,1-t.h);return{x:Math.min(e,Math.max(0,t.x+n)),y:Math.min(i,Math.max(0,t.y+r)),w:t.w,h:t.h}}if(i&&i>0){let a=t.w;e.includes(`e`)?a=t.w+n:e.includes(`w`)&&(a=t.w-n);let o=t.h;e.includes(`s`)?o=t.h+r:e.includes(`n`)&&(o=t.h-r);let s=o*i,c=e.includes(`e`)||e.includes(`w`),l=e.includes(`n`)||e.includes(`s`);c&&l?a=Math.abs(a-t.w)>=Math.abs(s-t.w)?a:s:l&&(a=s),a=Math.max(e_,a);let u=Math.max(e_,a/i),d=e.includes(`w`)?t.x+t.w-a:t.x,f=e.includes(`n`)?t.y+t.h-u:t.y;return d<0&&(a+=d,d=0,u=a/i),f<0&&(u+=f,f=0,a=u*i),d+a>1&&(a=1-d,u=a/i),f+u>1&&(u=1-f,a=u*i),a<.02||u<.02?t:{x:d,y:f,w:a,h:u}}let{x:a,y:o,w:s,h:c}=t;if(e.includes(`w`)){let e=Math.min(t_(t.x+n),t.x+t.w-e_);a=e,s=t.x+t.w-e}if(e.includes(`e`)&&(s=Math.min(Math.max(e_,t.w+n),1-t.x)),e.includes(`n`)){let e=Math.min(t_(t.y+r),t.y+t.h-e_);o=e,c=t.y+t.h-e}return e.includes(`s`)&&(c=Math.min(Math.max(e_,t.h+r),1-t.y)),{x:a,y:o,w:s,h:c}}var l_=9,u_=8;function d_(e,t,n,r,i){let a=l_/Math.max(1,r),o=l_/Math.max(1,i),s=e.x,c=e.x+e.w,l=e.y,u=e.y+e.h;if(t<s-a||t>c+a||n<l-o||n>u+o)return null;let d=Math.abs(n-l)<=o?`n`:Math.abs(n-u)<=o?`s`:``,f=Math.abs(t-s)<=a?`w`:Math.abs(t-c)<=a?`e`:``;return d&&f?`${d}${f}`:d||f||(t>=s&&t<=c&&n>=l&&n<=u?`move`:null)}var f_={move:`move`,n:`ns-resize`,s:`ns-resize`,e:`ew-resize`,w:`ew-resize`,ne:`nesw-resize`,sw:`nesw-resize`,nw:`nwse-resize`,se:`nwse-resize`};function p_({doc:e,time:t,playing:n,urlOf:r,selectedOverlay:i,selectedOverlays:a,onSelectOverlay:o,motionOf:s,onOverlayBox:c,onOverlayBoxEnd:l,onOverlayDragCancel:u,fontFamilyOf:d,showGuides:f,snap:p=!0,onRenderError:m,onToggleOverlay:h,onEditOverlayText:g,onOverlayContextMenu:v,pickingColor:y,onPickColor:b}){let x=_.useRef(null),S=_.useRef(null),C=_.useRef(null),[w,T]=_.useReducer(e=>e+1,0),E=_.useRef(null),D=_.useRef(!1),O=_.useMemo(()=>fu(e),[e]),k=_.useMemo(()=>pu(e),[e]),A=_.useMemo(()=>pu(e),[e]),j=_.useMemo(()=>{let t=new Set;for(let n of e.tracks)if(n.locked)for(let e of n.items)t.add(e.id);return t},[e]),M=_.useRef(null),[P,ee]=_.useState(`default`),[te,F]=_.useState(n_),[ne,I]=_.useState({}),L=_.useRef(null);_.useLayoutEffect(()=>{let e=S.current;if(!e)return;let t=new Eg(e,T);return C.current=t,()=>{t.dispose(),C.current=null}},[]),_.useLayoutEffect(()=>{let e=x.current,o=C.current;if(!e||!o)return;let c=e.getContext(`2d`,{alpha:!1});if(!c)return;let l=(e,t)=>{let n=r(e.path);return n?o.picture(e,t,n):null},u=(e,t)=>{if(!e.src)return null;let n=r(e.src);return n?o.overlayPicture(e,t,n):null};E.current=async()=>{o.setPlaying(n);try{let n=Object.keys(ne).length>0?k.map(e=>{let t=ne[e.id];return t?{...e,box:t}:e}):k,r=Object.keys(ne).length>0?A.map(e=>{let t=ne[e.id];return t?{...e,box:t}:e}):A;await Sg({ctx:c,canvas:e,clips:O,overlays:n,time:t,pictureOf:l,overlayPictureOf:u,...s?{motionOf:s}:{},...d?{fontFamilyOf:d}:{}}),f&&h_(c,e);let o=a&&a.length>0?a:i?[i]:[];m_(c,e,r,t,o,i,j),g_(c,e,te),L.current!==null&&(L.current=null,m?.(null))}catch(e){let t=e instanceof Error?e.message:String(e);L.current!==t&&(L.current=t,m?.(t))}finally{o.finish()}},D.current||(D.current=!0,(async()=>{try{for(;E.current;){let e=E.current;E.current=null,await e()}}finally{D.current=!1}})())},[e,O,k,A,t,n,r,i,a,w,s,d,f,te,ne,m,j]),_.useEffect(()=>{I({})},[e]);let re=_.useMemo(()=>{if(!i)return null;let e=A.find(e=>e.id===i);return!e||t<e.start||t>=e.start+e.duration?null:e},[A,i,t]),ie=e=>{let n=new Set(e),r=[0,.5,1],i=[0,.5,1];if(f){for(let e of[1/3,2/3])r.push(e),i.push(e);for(let e of[.05,.1])r.push(e,1-e),i.push(e,1-e)}for(let e of bi(k,t)){if(n.has(e.id))continue;let t=fi(e);r.push(t.x,t.x+t.w/2,t.x+t.w),i.push(t.y,t.y+t.h/2,t.y+t.h)}return{x:r,y:i}},R=e=>{let t=e.currentTarget.getBoundingClientRect();return{rect:t,x:t.width?(e.clientX-t.left)/t.width:0,y:t.height?(e.clientY-t.top)/t.height:0}},z=(e,n)=>{let r=bi(k,t);for(let t=r.length-1;t>=0;--t){let i=r[t],a=fi(i);if(e>=a.x&&e<=a.x+a.w&&n>=a.y&&n<=a.y+a.h)return i}return null},ae=(e,n,r)=>{if(r!==`move`||!a||a.length===0)return[{id:e.id,box:n}];let i=new Set(a);i.add(e.id);let o=new Map(bi(k,t).map(e=>[e.id,e])),s=[];for(let t of i){if(j.has(t))continue;let r=o.get(t);r&&s.push({id:t,box:t===e.id?n:fi(r)})}return s.length>0?s:[{id:e.id,box:n}]},oe=(e,t,n,i,a,o)=>{if(j.has(e.id))return;try{n.currentTarget.setPointerCapture(n.pointerId)}catch{}F(n_);let s=n.currentTarget,c=n.pointerId,l=o?.filter(e=>!j.has(e.id))??ae(e,a,t),d=()=>window.removeEventListener(`keydown`,f,!0);function f(e){if(e.key===`Escape`){e.preventDefault(),e.stopPropagation(),M.current=null,d(),F(n_),I({});try{s.hasPointerCapture(c)&&s.releasePointerCapture(c)}catch{}u?.()}}window.addEventListener(`keydown`,f,!0);let p=e.kind===`media`&&e.src?r(e.src):null;M.current={id:e.id,mode:t,x:n.clientX,y:n.clientY,box:a,group:l.length>0?l:[{id:e.id,box:a}],width:i.width,height:i.height,...p?{aspect:C.current?.aspectOf(p)??void 0}:{},detach:d},n.preventDefault()},se=e=>{if(e.button!==0)return;let{rect:t,x:n,y:r}=R(e);if(!t.width||!t.height)return;if(y&&b){e.preventDefault();let t=e.currentTarget,i=t.getContext(`2d`),a=Math.min(t.width-1,Math.max(0,Math.floor(n*t.width))),o=Math.min(t.height-1,Math.max(0,Math.floor(r*t.height))),s=i?.getImageData(a,o,1,1).data;s&&b(`#${[s[0],s[1],s[2]].map(e=>(e??0).toString(16).padStart(2,`0`)).join(``)}`);return}let i=z(n,r);if((e.metaKey||e.ctrlKey)&&h&&i)e.preventDefault(),h(i.id);else{if(re&&c&&!j.has(re.id)){let i=fi(re),a=d_(i,n,r,t.width,t.height);if(a){oe(re,a,e,t,i);return}}if(i){let n=(a??[]).includes(i.id);if(n||o(i.id),c&&!j.has(i.id)){let r=fi(i);oe(i,`move`,e,t,r,n?void 0:[{id:i.id,box:r}])}}else o(null)}},ce=e=>{let t=M.current;if(!t){let{rect:t,x:n,y:r}=R(e),i=`default`;if(re&&!j.has(re.id)){let e=d_(fi(re),n,r,t.width,t.height);e&&(i=f_[e])}if(i==="default"){let e=z(n,r);e&&!j.has(e.id)&&(i=`move`)}i!==P&&ee(i);return}let n=(e.clientX-t.x)/Math.max(1,t.width),r=(e.clientY-t.y)/Math.max(1,t.height);if(t.mode===`move`){let i=Math.min(...t.group.map(e=>e.box.x)),a=Math.min(...t.group.map(e=>e.box.y)),o=Math.max(...t.group.map(e=>e.box.x+e.box.w)),s=Math.max(...t.group.map(e=>e.box.y+e.box.h)),l=Math.max(0,1-(o-i)),u=Math.max(0,1-(s-a)),d={x:Math.min(l,Math.max(0,i+n)),y:Math.min(u,Math.max(0,a+r)),w:o-i,h:s-a},f=d;if(p&&!e.altKey){let e=a_(d,ie(t.group.map(e=>e.id)),u_/Math.max(1,t.width),u_/Math.max(1,t.height));f=e.box,F(t=>s_(t,e.guides)?t:e.guides)}else F(e=>e.x.length>0||e.y.length>0?n_:e);let m=f.x-i,h=f.y-a;for(let e of t.group){let t={...e.box,x:e.box.x+m,y:e.box.y+h};c?.(e.id,t),I(n=>({...n,[e.id]:t}))}return}let i=e.shiftKey?void 0:t.aspect,a=c_(t.mode,t.box,n,r,i);if(p&&!e.altKey){let e=o_(a,t.mode,i,ie([t.id]),u_/Math.max(1,t.width),u_/Math.max(1,t.height));c?.(t.id,e.box),I(n=>({...n,[t.id]:e.box})),F(t=>s_(t,e.guides)?t:e.guides)}else F(e=>e.x.length>0||e.y.length>0?n_:e),c?.(t.id,a),I(e=>({...e,[t.id]:a}))},B=e=>{let t=M.current;if(!t)return;t.detach(),M.current=null,F(e=>e.x.length>0||e.y.length>0?n_:e);try{e.currentTarget.hasPointerCapture(e.pointerId)&&e.currentTarget.releasePointerCapture(e.pointerId)}catch{}let n=l?.();n&&typeof n.then==`function`?n.then(e=>{e===!1&&I({})}).catch(()=>I({})):n===!1?I({}):n===void 0&&l&&window.setTimeout(()=>I({}),0)};return N.jsxs(`div`,{className:`nle-preview-wrap`,children:[N.jsx(`canvas`,{ref:x,width:e.settings.width,height:e.settings.height,onPointerDown:se,onPointerMove:ce,onPointerUp:B,onPointerCancel:B,onDoubleClick:e=>{if(!g)return;let{rect:t,x:n,y:r}=R(e);if(!t.width||!t.height)return;let i=z(n,r);!i||i.kind!==`text`&&i.kind!==`caption`||(e.preventDefault(),g(i.id))},onContextMenu:e=>{if(!v)return;let{rect:t,x:n,y:r}=R(e);if(!t.width||!t.height)return;let i=z(n,r);i&&(e.preventDefault(),v(i,e))},style:{cursor:y?`crosshair`:P,aspectRatio:`${e.settings.width} / ${e.settings.height}`},className:`nle-preview-canvas`}),N.jsx(`div`,{ref:S,"aria-hidden":!0,className:`nle-frame-host`})]})}function m_(e,t,n,r,i,a,o){if(i.length===0)return;e.save();let s=Math.max(6,t.width/150);e.strokeStyle=`rgba(255,255,255,0.85)`,e.lineWidth=Math.max(2,t.width/500);let c=[];for(let a of i){let i=n.find(e=>e.id===a);if(!i||r<i.start||r>=i.start+i.duration)continue;let o=fi(i),s={id:a,x:o.x*t.width,y:o.y*t.height,w:o.w*t.width,h:o.h*t.height};c.push(s),e.strokeRect(s.x,s.y,s.w,s.h)}let l=c.length===1?c[0]:void 0,u=(a!==null&&!o?.has(a)?c.find(e=>e.id===a):void 0)??(l&&!o?.has(l.id)?l:null);if(!u){e.restore();return}let d=u.x,f=u.y,p=u.x+u.w,m=u.y+u.h,h=[[d,f],[(d+p)/2,f],[p,f],[d,(f+m)/2],[p,(f+m)/2],[d,m],[(d+p)/2,m],[p,m]];e.fillStyle=`rgba(255,255,255,0.9)`;for(let[t,n]of h)e.fillRect(t-s/2,n-s/2,s,s);e.restore()}function h_(e,t){let{width:n,height:r}=t;e.save(),e.strokeStyle=`rgba(255,255,255,0.28)`,e.lineWidth=Math.max(1,n/1400);let i=Math.max(4,n/160);e.setLineDash([i,i]),e.beginPath();for(let t of[1/3,2/3])e.moveTo(n*t,0),e.lineTo(n*t,r),e.moveTo(0,r*t),e.lineTo(n,r*t);e.stroke(),e.setLineDash([]),e.strokeStyle=`rgba(255,255,255,0.34)`;for(let t of[.05,.1])e.strokeRect(n*t,r*t,n*(1-t*2),r*(1-t*2));e.restore()}function g_(e,t,n){if(n.x.length!==0||n.y.length!==0){e.save(),e.strokeStyle=`rgba(56,189,248,0.95)`,e.lineWidth=Math.max(1.5,t.width/700),e.beginPath();for(let r of n.x)e.moveTo(r*t.width,0),e.lineTo(r*t.width,t.height);for(let r of n.y)e.moveTo(0,r*t.height),e.lineTo(t.width,r*t.height);e.stroke(),e.restore()}}function __(e=0){let t=e,n=new Set;return{get:()=>t,set(e){if(e!==t){t=e;for(let e of n)e()}},subscribe(e){return n.add(e),()=>{n.delete(e)}}}}function v_(e,t){let n=Math.max(1,Math.round(t)||1),r=Math.max(0,e),i=Math.floor(r),a=Math.min(n-1,Math.floor((r-i)*n));return[Math.floor(i/3600),Math.floor(i%3600/60),i%60,a].map(e=>String(e).padStart(2,`0`)).join(`:`)}function y_({playhead:e,...t}){let n=_.useSyncExternalStore(e.subscribe,e.get);return N.jsx(p_,{...t,time:n})}function b_({playhead:e,fps:t,className:n}){let r=_.useSyncExternalStore(e.subscribe,e.get);return N.jsx(`span`,{className:n,children:v_(r,t)})}var x_=e=>encodeURIComponent(e),S_=new Map,C_=_.forwardRef(function({timelinePath:e,timelineId:t,timelineName:n,projectContext:r,onProjectChanged:i,onRevisionChange:a,hideAgent:o,onContextChange:s},c){let l=ee(),{t:u}=z(),d=S_.get(e),[f,p]=_.useState(()=>d?.selections??[]),m=f.length>0?f[f.length-1]:null,[h,g]=_.useState(!1),[v,y]=_.useState(!1),[b,S]=_.useState(!1),[C,w]=_.useState(null),[T,E]=_.useState(!1),[D,O]=_.useState(null),k=_.useRef(new Map),A=_.useMemo(()=>__(d?.playhead??0),[e]),j=_.useRef(!1);_.useEffect(()=>{let e=()=>{j.current=!0},t=()=>{j.current=!1};return window.addEventListener(`pointerdown`,e,!0),window.addEventListener(`pointerup`,t,!0),window.addEventListener(`pointercancel`,t,!0),window.addEventListener(`blur`,t),()=>{window.removeEventListener(`pointerdown`,e,!0),window.removeEventListener(`pointerup`,t,!0),window.removeEventListener(`pointercancel`,t,!0),window.removeEventListener(`blur`,t)}},[]);let{data:M,doc:P,revision:te,loading:ne,busy:I,error:L,notice:re,canUndo:ie,canRedo:R,refresh:ae,applyOps:oe,undo:se,redo:ce,clearNotice:B}=xs(e,_.useCallback(()=>{if(j.current)return!0;let e=document.activeElement;if(!e)return!1;let t=e.tagName;return t===`INPUT`||t===`TEXTAREA`||t===`SELECT`||e.isContentEditable},[])),V=Cm(P,e,A,h,g),H=_.useRef(P);H.current=P;let le=_.useRef(f);le.current=f,_.useEffect(()=>{let t=e,n=()=>{let e=S_.get(t)??{playhead:A.get(),selections:le.current};e.playhead=A.get(),S_.set(t,e)};return n(),A.subscribe(n)},[e,A]),_.useEffect(()=>{let t=S_.get(e)??{playhead:A.get(),selections:[]};t.selections=f,S_.set(e,t)},[f,e,A]),_.useEffect(()=>{te>0&&a?.(te)},[te,e,a]),_.useEffect(()=>{if(!P||f.length===0)return;let e=f.filter(e=>fn(P,e)!==null);e.length!==f.length&&p(e)},[P,f]);let ue=_.useCallback((e,t=`replace`)=>{p(e?t===`toggle`?t=>t.some(t=>pn(t,e))?t.filter(t=>!pn(t,e)):e.kind===`track`?[e]:[...t.filter(e=>e.kind!==`track`),e]:[e]:[])},[]),U=_.useCallback(async(e,t)=>{try{return await oe(e)!==null}catch(e){return l(F(e),`err`),!1}},[oe,l]),de=_.useCallback(()=>{i?.(),ae({external:!0}).catch(e=>l(F(e),`err`))},[ae,l,i]);_.useEffect(()=>{s?.({timelinePath:e,revision:te,selection:m,playheadStore:A})},[s,e,te,m,A]),_.useImperativeHandle(c,()=>({applyOps:(e,t=`edit`)=>U(e,t),getPlayhead:()=>A.get(),getDoc:()=>H.current,refreshFromAgent:de}),[U,A,de]);let W=_.useCallback(async()=>{try{await se()}catch(e){l(F(e),`err`)}},[se,l]),G=_.useCallback(async()=>{try{await ce()}catch(e){l(F(e),`err`)}},[ce,l]),fe=_.useCallback(e=>({kind:`overlay`,id:e,trackId:H.current?.tracks.find(t=>(t.overlays??[]).some(t=>t.id===e))?.id??``}),[]),pe=_.useCallback(e=>{e?ue(fe(e),`replace`):p([])},[ue,fe]),me=_.useCallback(e=>{ue(fe(e),`toggle`)},[ue,fe]),K=_.useCallback((e,t)=>{k.current.set(e,t)},[]),he=_.useCallback(async()=>{let e=[...k.current.entries()];if(k.current.clear(),e.length===0)return!0;let t=e.map(([e,t])=>({op:`update_overlay`,id:e,box:{x:Math.min(1,Math.max(0,t.x)),y:Math.min(1,Math.max(0,t.y)),w:Math.min(1,Math.max(.01,t.w)),h:Math.min(1,Math.max(.01,t.h))}}));return U(t,t.length>1?`move overlay boxes`:`move overlay box`)},[U]),ge=_.useCallback(e=>{let t=P?Math.max(0,w_(P)):0,n=Math.max(0,Math.min(t,A.get()+e));V.seek(n)},[P,V,A]);_.useEffect(()=>{let e=e=>{let t=e.target;if(t){let n=t.tagName;if((n!==`INPUT`||t.type!==`range`||e.code!==`Space`)&&(n===`INPUT`||n===`TEXTAREA`||n===`SELECT`||t.isContentEditable))return}if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()===`z`){e.preventDefault(),e.shiftKey?G():W();return}if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()===`y`){e.preventDefault(),G();return}let n=H.current;if(!n)return;if(e.code===`Space`){e.preventDefault(),g(e=>!e);return}if(e.key===`Home`){e.preventDefault(),V.seek(0);return}if(e.key===`End`){e.preventDefault(),V.seek(w_(n));return}if(e.key===`ArrowLeft`||e.key===`ArrowRight`){e.preventDefault();let t=e.key===`ArrowLeft`?-1:1,r=n.fps||30;ge(t*(e.shiftKey?1:1/r));return}let r=le.current.filter(e=>e.kind!==`track`);if(r.length!==0){if(e.key===`Delete`||e.key===`Backspace`){let t=[];for(let e of r)if(e.kind===`clip`){let r=n.tracks.flatMap(e=>e.clips??[]).find(t=>t.id===e.id),i=r?bn(r):null;i&&t.push(i)}else{let r=n.tracks.flatMap(e=>e.overlays??[]).find(t=>t.id===e.id),i=r?wn(r):null;i&&t.push(i)}t.length>0&&(e.preventDefault(),U(t,r.length>1?`remove selection`:`remove item`).then(e=>e&&p([])))}else{if(e.key.toLowerCase()===`s`&&!e.ctrlKey&&!e.metaKey&&!e.altKey){let t=A.get(),i=[];for(let e of r){if(e.kind!==`clip`)continue;let r=n.tracks.flatMap(e=>e.clips??[]).find(t=>t.id===e.id),a=r?yn(r,t):null;a&&i.push(a)}i.length>0&&(e.preventDefault(),U(i,i.length>1?`split clips`:`split clip`))}if(e.key.toLowerCase()===`d`&&(e.ctrlKey||e.metaKey)){let t=[];for(let e of r){if(e.kind!==`clip`)continue;let r=n.tracks.flatMap(e=>e.clips??[]).find(t=>t.id===e.id),i=r?xn(r):null;i&&t.push(i)}t.length>0&&(e.preventDefault(),U(t,t.length>1?`duplicate clips`:`duplicate clip`))}}}};return window.addEventListener(`keydown`,e),()=>window.removeEventListener(`keydown`,e)},[U,G,W,V,A,ge]);let _e=_.useCallback(async()=>{let t=e.trim();if(t){S(!0);try{let e=await x(`/api/timeline/check?path=`+x_(t));w(e),E(!0)}catch(e){l(F(e),`err`)}finally{S(!1)}}},[e,l]),ve=P?w_(P):0,ye=P?.fps||30;return N.jsxs(`div`,{className:`nle-page`,children:[N.jsxs(`div`,{className:`nle-topbar`,children:[N.jsx(`div`,{className:`nle-editor-identity`,children:!r&&N.jsx(`span`,{className:`nle-editor-timeline`,children:n||t||u(`时间线`)})}),N.jsxs(`div`,{className:`nle-topbar-meta`,children:[M?.path&&N.jsxs(`span`,{className:`muted`,title:M.path,style:{fontSize:11},children:[`rev `,te]}),ne&&N.jsx(`span`,{className:`badge warn`,children:u(`载入中…`)}),I&&N.jsx(`span`,{className:`badge warn`,children:u(`写入中…`)}),L&&N.jsx(`span`,{className:`badge err`,title:L,children:u(`出错`)})]}),N.jsxs(`div`,{className:`nle-topbar-actions`,children:[N.jsxs(`button`,{type:`button`,className:`sm ghost`,disabled:!ie||I,onClick:()=>void W(),title:u(`撤销（Ctrl/Cmd+Z）`),children:[`↩ `,u(`撤销`)]}),N.jsxs(`button`,{type:`button`,className:`sm ghost`,disabled:!R||I,onClick:()=>void G(),title:u(`重做（Ctrl/Cmd+Shift+Z）`),children:[`↪ `,u(`重做`)]}),N.jsx(`button`,{type:`button`,className:`sm ghost`,disabled:!P||b,onClick:()=>void _e(),title:u(`检查时间线`),children:u(b?`检查中…`:`检查`)}),N.jsx(`button`,{type:`button`,className:`sm ghost`,disabled:!P,onClick:()=>{y(!0),document.querySelector(`.nle-advanced`)?.scrollIntoView({behavior:`smooth`,block:`start`})},title:u(`原始 ops、状态、快照、分镜与导出`),children:u(`高级与导出`)})]})]}),(L||re||V.fontWarning||V.renderError||V.warnings.length>0)&&N.jsxs(`div`,{className:`nle-banners`,children:[L&&N.jsx(`div`,{className:`nle-banner err`,children:L}),re&&N.jsxs(`div`,{className:`nle-banner info`,children:[N.jsx(`span`,{children:re}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:B,children:`✕`})]}),V.fontWarning&&N.jsx(`div`,{className:`nle-banner warn`,children:u(`字体：{msg}`,{msg:V.fontWarning})}),V.renderError&&N.jsx(`div`,{className:`nle-banner err`,children:u(`预览：{msg}`,{msg:V.renderError})}),V.warnings.length>0&&N.jsxs(`div`,{className:`nle-banner warn nle-warnings`,children:[N.jsx(`span`,{children:V.warnings.join(`；`)}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:V.dismissWarnings,children:`✕`})]})]}),T&&C&&N.jsxs(`div`,{className:`nle-check-panel card`,children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsx(`strong`,{children:u(`时间线检查`)}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>E(!1),children:`✕`})]}),N.jsx(mt,{value:C})]}),N.jsxs(`div`,{className:`nle-workspace${o?` no-side`:``}`,children:[N.jsxs(`div`,{className:`nle-main-col`,children:[N.jsxs(`div`,{className:`nle-top-row`,children:[N.jsxs(`div`,{className:`nle-preview-pane card`,children:[N.jsxs(`div`,{className:`nle-preview-head`,children:[N.jsxs(`div`,{className:`row gap-sm`,children:[N.jsx(`button`,{type:`button`,className:`primary sm`,disabled:!V.editDoc,onClick:()=>g(e=>!e),title:`Play/Pause (Space)`,children:h?`⏸`:`▶`}),N.jsx(b_,{playhead:A,fps:ye,className:`nle-timecode`}),N.jsxs(`span`,{className:`muted`,children:[`/ `,ve.toFixed(2),`s`]})]}),N.jsxs(`div`,{className:`row gap-sm`,children:[V.editDoc&&N.jsxs(`span`,{className:`muted`,children:[V.editDoc.settings.width,`×`,V.editDoc.settings.height,` @ `,V.editDoc.settings.frameRate,`fps`]}),P?.name&&N.jsx(`span`,{className:`badge`,children:P.name})]})]}),N.jsx(`div`,{className:`nle-preview-stage`,children:V.editDoc?N.jsx(y_,{playhead:A,doc:V.editDoc,playing:h,urlOf:V.urlOf,selectedOverlay:m?.kind===`overlay`?m.id:null,selectedOverlays:f.filter(e=>e.kind===`overlay`).map(e=>e.id),onSelectOverlay:pe,onToggleOverlay:me,motionOf:V.motionOf,fontFamilyOf:V.fontFamilyOf,onRenderError:V.setRenderError,onOverlayBox:K,onOverlayBoxEnd:he,onOverlayDragCancel:()=>{k.current.clear()},pickingColor:D!==null,onPickColor:e=>{let t=D;O(null),t&&U([{op:`set_effect`,id:t,key:{color:e}}],`set chroma key`)},snap:!0}):N.jsx(`div`,{className:`muted nle-preview-placeholder`,children:u(ne?`正在载入时间线…`:`尚未载入时间线`)})})]}),N.jsx(`div`,{className:`nle-inspector-pane card`,children:N.jsx(rs,{doc:P??{width:1920,height:1080,tracks:[]},selected:fn(P,m),selection:m,onApply:U,disabled:I||!P,pickingKeyColor:D!==null&&m?.kind===`clip`&&m.id===D,onToggleKeyPick:e=>O(t=>t===e?null:e)})})]}),P?N.jsx(vs,{doc:P,playheadStore:A,selections:f,onSelect:ue,onSeek:V.seek,onApply:U,disabled:I,playing:h}):N.jsx(`div`,{className:`card nle-timeline-empty muted`,children:u(ne?`正在载入时间线…`:`打开一条时间线开始剪辑。`)})]}),!o&&N.jsx(`div`,{className:`nle-side-col`,children:N.jsx(dn,{timelinePath:e,timelineId:t,timelineName:n,projectContext:r,revision:te,selection:m,playheadStore:A,onTimelineChanged:de})})]}),N.jsxs(`details`,{className:`nle-advanced card`,open:v,onToggle:e=>y(e.currentTarget.open),children:[N.jsx(`summary`,{children:u(`高级 · 原始 ops / 状态 / 快照 / 分镜 / 导出`)}),N.jsx(cn,{timelinePath:e},e)]})]})});function w_(e){let t=0;for(let n of e.tracks??[]){for(let e of n.clips??[])t=Math.max(t,(e.at||0)+(e.for||0));for(let e of n.overlays??[])t=Math.max(t,(e.at||0)+(e.for||0))}return t}function T_(e,t){let n=new Set(e.tracks.map(e=>e.id).filter(Boolean));for(let e=1;e<1e3;e+=1){let r=`${t}-${e}`;if(!n.has(r))return r}return`${t}-${Date.now()}`}function E_({projectRef:e,timelinePath:t,editorRef:n}){let r=ee(),{t:i}=z(),[a,o]=_.useState(null),[s,c]=_.useState(``),[l,u]=_.useState(!1),d=_.useCallback(()=>{e.trim()&&x(`/api/project/resources?project=`+encodeURIComponent(e.trim())).then(o).catch(()=>o(null))},[e]);_.useEffect(()=>{d()},[d,t]);let f=async e=>{let a=n.current;if(!a||!e.name)return;let o=a.getDoc();if(!o)r(i(`当前时间线尚未加载`),`err`);else{c(e.name);try{let n=`../media/${e.name}`,s=e.kind||`other`,c=s===`audio`?`audio`:`video`,l=o.tracks.find(e=>e.kind===c),u=[];if(!l){let e=T_(o,c);u.push({op:`add_track`,kind:c,id:e}),l={...o.tracks[0]??{kind:c},id:e,kind:c}}let d=3;if(s===`video`||s===`audio`)try{let e=await x(`/api/timeline/probe?path=`+encodeURIComponent(t)+`&src=`+encodeURIComponent(n));typeof e.duration==`number`&&e.duration>0&&(d=e.duration)}catch{}u.push({op:`add_clip`,src:n,at:a.getPlayhead(),for:Math.max(.05,Math.round(d*1e3)/1e3),...l?.id?{trackId:l.id}:{}}),await a.applyOps(u,`add project media`)&&r(i(`已加入时间线：{name}`,{name:e.name}),`ok`)}catch(e){r(F(e),`err`)}finally{c(``)}}};return l?N.jsx(`div`,{className:`project-bin-collapsed`,children:N.jsxs(`button`,{type:`button`,className:`sm`,onClick:()=>u(!1),children:[`▸ `,i(`项目素材`),a?` (${a.media.length})`:``]})}):N.jsxs(`div`,{className:`project-bin`,children:[N.jsxs(`div`,{className:`project-bin-head`,children:[N.jsx(`strong`,{children:i(`项目素材`)}),N.jsxs(`div`,{className:`row gap-sm`,children:[N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:d,title:i(`刷新`),children:`↻`}),N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>u(!0),title:i(`折叠`),children:`✕`})]})]}),!a&&N.jsx(`div`,{className:`muted`,children:i(`暂无项目共享资源`)}),a&&N.jsxs(N.Fragment,{children:[N.jsxs(`div`,{className:`project-bin-section`,children:[N.jsx(`div`,{className:`project-bin-title`,children:i(`媒体 media/`)}),a.media.length===0?N.jsx(`div`,{className:`muted`,children:i(`把素材放进项目 media/ 目录`)}):a.media.map(e=>N.jsxs(`div`,{className:`project-bin-row`,children:[N.jsxs(`span`,{className:`project-bin-name`,title:e.path,children:[e.kind===`image`?`▣`:e.kind===`audio`?`♪`:`▶`,` `,e.name]}),N.jsx(`button`,{type:`button`,className:`sm`,disabled:!!s,onClick:()=>void f(e),children:s===e.name?`…`:i(`+ 时间线`)})]},e.name))]}),N.jsxs(`div`,{className:`project-bin-section`,children:[N.jsx(`div`,{className:`project-bin-title`,children:i(`字体 fonts/`)}),a.fonts.length===0?N.jsx(`div`,{className:`muted`,children:i(`项目根 fonts/ 可放共享字体`)}):N.jsx(`div`,{className:`project-bin-chips`,children:a.fonts.map(e=>N.jsx(`span`,{className:`badge`,children:e.name},e.name))})]}),N.jsxs(`div`,{className:`project-bin-section`,children:[N.jsx(`div`,{className:`project-bin-title`,children:i(`模块 templates/`)}),a.templates.length===0?N.jsx(`div`,{className:`muted`,children:i(`项目根 templates/ 可放共享 motion 模板`)}):N.jsx(`div`,{className:`project-bin-chips`,children:a.templates.map(e=>N.jsx(`span`,{className:`badge`,children:e.name},e.name))})]}),a.notes.length>0&&N.jsxs(`div`,{className:`project-bin-section`,children:[N.jsx(`div`,{className:`project-bin-title`,children:i(`笔记 notes/`)}),N.jsx(`div`,{className:`project-bin-chips`,children:a.notes.map(e=>N.jsx(`span`,{className:`badge`,children:e.name},e.name))})]})]})]})}var e1=e=>encodeURIComponent(e);function t1(e,t){return e.name!==t.name||e.root!==t.root||e.defaultTimeline!==t.defaultTimeline||e.timelines.length!==t.timelines.length?!1:e.timelines.every((e,n)=>{let r=t.timelines[n];return!!r&&e.id===r.id&&e.name===r.name&&e.path===r.path&&e.revision===r.revision})}function n1({onNleChange:e}){let t=ee(),{t:n}=z(),[r,i]=_.useState(``),[a,o]=_.useState(!1),[s,c]=_.useState([]),[l,u]=_.useState(``),[d,f]=_.useState(null),[p,m]=_.useState(``),[h,g]=_.useState(!1),[v,y]=_.useState(``),[b,S]=_.useState(!1),[w,T]=_.useState(null),[E,D]=_.useState(``),[O,k]=_.useState(!1),[A,j]=_.useState(!1),[M,P]=_.useState([]),[te,ne]=_.useState(`mp4`),[I,L]=_.useState(`project`),[re,ie]=_.useState(``),[R,ae]=_.useState(!1),[oe,se]=_.useState(``),[ce,V]=_.useState([]),H=_.useRef(null),le=_.useRef(!1),ue=_.useMemo(()=>__(0),[]),[U,de]=_.useState(null),W=(e,t,n)=>{let r=n||``;if(!r||!t.timelines.some(e=>e.id===r))try{r=localStorage.getItem(`vivat.projectActive.`+e)||``}catch{r=``}r&&t.timelines.some(e=>e.id===r)||(r=t.defaultTimeline||t.timelines[0]?.id||``),f(t),m(r),y(``);try{localStorage.setItem(`vivat.projectName`,t.name),localStorage.setItem(`vivat.projectId`,t.id||``),r&&localStorage.setItem(`vivat.projectActive.`+e,r)}catch{}},G=_.useCallback(async()=>{try{let e=await x(`/api/projects`);c(e.projects||[]),u(e.storeDir||``)}catch{}},[]),fe=_.useCallback(async(e,t,n=!1)=>{let r=e.trim();if(r){g(!0),y(``);try{let e=await x(`/api/project?name=`+e1(r));W(e.root,e,t)}catch(e){if(n)try{localStorage.removeItem(`vivat.projectName`),localStorage.removeItem(`vivat.projectId`)}catch{}else y(F(e))}finally{g(!1)}}},[]);_.useEffect(()=>{G()},[G]),_.useEffect(()=>{if(le.current)return;le.current=!0;let e=``;try{e=localStorage.getItem(`vivat.projectName`)||localStorage.getItem(`vivat.projectId`)||``}catch{e=``}e&&fe(e,void 0,!0)},[fe]);let pe=async()=>{let e=r.trim();if(!e)t(n(`先输入项目名称`),`err`);else{g(!0),y(``);try{let r=await C(`/api/project`,{name:e,width:1920,height:1080,fps:30});W(r.root,r),i(``),o(!1),G(),t(n(`已创建项目 {name}`,{name:r.name}),`ok`)}catch(e){y(F(e)),t(F(e),`err`)}finally{g(!1)}}},me=_.useCallback(async()=>{let e=d;if(e&&(typeof document>`u`||document.visibilityState!==`hidden`))try{let t=await x(`/api/project?id=`+e1(e.id||e.name));f(e=>e&&t1(e,t)?e:t),m(e=>{if(e&&t.timelines.some(t=>t.id===e))return e;let n=t.defaultTimeline||t.timelines[0]?.id||``;try{localStorage.setItem(`vivat.projectActive.`+t.root,n)}catch{}return n})}catch{}},[d]);_.useEffect(()=>{if(!d)return;let e=window.setInterval(()=>void me(),3e3);return()=>window.clearInterval(e)},[d,me]);let K=_.useMemo(()=>d&&(d.timelines.find(e=>e.id===p)||d.timelines.find(e=>e.id===d.defaultTimeline)||d.timelines[0])||null,[d,p]),he=_.useMemo(()=>d?{root:d.root,name:d.name,manifest:`vivat.project.json`,defaultTimeline:d.defaultTimeline,timelines:d.timelines.map(e=>({id:e.id,name:e.name,revision:e.revision}))}:null,[d]),ge=e=>{if(m(e),d)try{localStorage.setItem(`vivat.projectActive.`+d.root,e)}catch{}},_e=_.useCallback((e,t)=>{f(n=>{if(!n)return n;let r=!1,i=n.timelines.map(n=>n.id===e&&n.revision!==t?(r=!0,{...n,revision:t}):n);return r?{...n,timelines:i}:n})},[]),ve=e=>{if(e===`project-rename`){if(!d)return;D(d.name)}else if(e===`new`){if(!d)return;D(``)}else if(e===`duplicate`&&K)D(`${K.name} copy`);else if(e===`rename`&&K)D(K.name);else return;T(e)},ye=async()=>{if(!d||!w)return;let e=E.trim();if(w===`rename`&&!e)t(n(`显示名称不能为空`),`err`);else if(w===`project-rename`&&!e)t(n(`先输入项目名称`),`err`);else{k(!0);try{if(w===`project-rename`){let r=await C(`/api/project/rename`,{project:d.id||d.name,name:e});f(r);try{localStorage.setItem(`vivat.projectName`,r.name)}catch{}G(),t(n(`项目已重命名为 {name}`,{name:r.name}),`ok`)}else if(w===`new`){let t=await C(`/api/project/timeline/create`,{project:d.id||d.name,name:e});await me(),ge(t.timeline?.id||``)}else if(w===`duplicate`&&K){let t=await C(`/api/project/timeline/duplicate`,{project:d.id||d.name,from:K.id,name:e});await me(),ge(t.timeline?.id||``)}else w===`rename`&&K&&(await C(`/api/project/timeline/rename`,{project:d.id||d.name,id:K.id,name:e}),await me());T(null)}catch(e){t(F(e),`err`)}finally{k(!1)}}},be=async()=>{if(d&&K){if(d.timelines.filter(e=>e.id!==K.id).length===0)t(n(`项目至少保留一条时间线`),`err`);else if(window.confirm(n(`删除时间线「{title}」({id}) 及其目录？`,{title:K.name,id:K.id})))try{let e=await C(`/api/project/timeline/remove`,{project:d.id||d.name,id:K.id});f(e),ge(e.defaultTimeline||e.timelines[0]?.id||``),t(n(`已删除时间线 {id}`,{id:K.id}),`ok`)}catch(e){t(F(e),`err`)}}},xe=d&&K?d.timelines.findIndex(e=>e.id===K.id):-1,Se=async e=>{if(d&&K)try{let r=await C(`/api/project/timeline/move`,{project:d.id||d.name,id:K.id,to:e});f(r),t(n(`已调整时间线排序`),`ok`)}catch(e){t(F(e),`err`)}},Ce=()=>{d&&K&&(P([K.id]),ne(`mp4`),L(`project`),ie(``),V([]),se(``),j(!0))},we=e=>{P(t=>t.includes(e)?t.filter(t=>t!==e):[...t,e])},Te=async()=>{if(!d)return;let e=d.timelines.filter(e=>M.includes(e.id));if(e.length===0){t(n(`至少勾选一条时间线`),`err`);return}ae(!0),V([]);let r=[];for(let t=0;t<e.length;t+=1){let i=e[t];se(n(`正在导出 {title}（{i}/{n}）…`,{title:i.name,i:t+1,n:e.length}));try{let e=await C(`/api/timeline/export`,{path:i.path,container:te,preset:I,...re?{quality:re}:{}});r.push({timelineId:i.id,name:i.name,ok:!0,result:e})}catch(e){r.push({timelineId:i.id,name:i.name,ok:!1,error:F(e)})}V([...r])}ae(!1),se(``);let i=r.filter(e=>e.ok).length;t(n(`导出完成：{ok}/{n} 条成功`,{ok:i,n:e.length}),i===e.length?`ok`:`err`)},Ee=_.useCallback(()=>{me()},[me]),et=_.useCallback(()=>{H.current?.refreshFromAgent(),me()},[me]),tt=U&&K&&U.timelinePath===K.path?U:null,rt=!!(d&&K);return _.useEffect(()=>(e?.(rt),()=>{rt&&e?.(!1)}),[e,rt]),rt?N.jsxs(`div`,{className:`projects-page nle-mode`,children:[N.jsxs(`div`,{className:`project-header`,children:[N.jsxs(`div`,{className:`ph-left`,children:[N.jsx(`button`,{type:`button`,className:`icon-btn`,onClick:()=>{f(null),m(``),y(``),S(!1);try{localStorage.removeItem(`vivat.projectName`),localStorage.removeItem(`vivat.projectId`)}catch{}},title:n(`返回项目列表`),"aria-label":n(`返回项目列表`),children:N.jsx(B,{name:`arrow-left`,size:16})}),N.jsx(`img`,{className:`nle-header-logo`,src:`/brand/logo-mark.svg`,alt:``}),N.jsx(`span`,{className:`ph-name`,title:`${d.name}
${d.root}`,children:d.name})]}),N.jsxs(`div`,{className:`project-tabs`,role:`tablist`,"aria-label":n(`时间线`),children:[d.timelines.map(e=>N.jsx(`button`,{type:`button`,role:`tab`,"aria-selected":e.id===K.id,className:`project-tab${e.id===K.id?` active`:``}`,onClick:()=>ge(e.id),title:`${e.name} · ${e.id} · rev ${e.revision}`,children:N.jsx(`span`,{className:`project-tab-title`,children:e.name})},e.id)),N.jsx(`button`,{type:`button`,className:`project-tab project-tab-add`,onClick:()=>ve(`new`),title:n(`新建时间线`),"aria-label":n(`新建时间线`),children:N.jsx(B,{name:`plus`,size:14})})]}),N.jsxs(`div`,{className:`ph-actions`,children:[N.jsxs(`button`,{type:`button`,className:`sm`,onClick:Ce,children:[N.jsx(B,{name:`download`,size:13}),` `,n(`导出`)]}),N.jsx(`button`,{type:`button`,className:`icon-btn`,onClick:()=>S(e=>!e),title:n(`更多`),"aria-label":n(`更多操作`),"aria-expanded":b,children:N.jsx(B,{name:`more`,size:16})}),b&&N.jsxs(N.Fragment,{children:[N.jsx(`div`,{className:`menu-scrim`,onClick:()=>S(!1)}),N.jsxs(`div`,{className:`menu`,role:`menu`,children:[N.jsx(`button`,{type:`button`,role:`menuitem`,onClick:()=>{S(!1),ve(`duplicate`)},children:n(`复制为…`)}),N.jsx(`button`,{type:`button`,role:`menuitem`,onClick:()=>{S(!1),ve(`rename`)},children:n(`重命名`)}),xe>0&&N.jsx(`button`,{type:`button`,role:`menuitem`,onClick:()=>{S(!1),Se(0)},children:n(`设为默认时间线`)}),xe>0&&N.jsx(`button`,{type:`button`,role:`menuitem`,onClick:()=>{S(!1),Se(xe-1)},children:n(`上移`)}),d&&xe>=0&&xe<d.timelines.length-1&&N.jsx(`button`,{type:`button`,role:`menuitem`,onClick:()=>{S(!1),Se(xe+1)},children:n(`下移`)}),N.jsx(`hr`,{}),N.jsx(`button`,{type:`button`,role:`menuitem`,onClick:()=>{S(!1),ve(`project-rename`)},children:n(`重命名项目`)}),N.jsx(`button`,{type:`button`,role:`menuitem`,className:`danger`,disabled:d.timelines.length<=1,onClick:()=>{S(!1),be()},children:n(`删除时间线`)})]})]})]})]}),v&&N.jsx(`div`,{className:`nle-banner err`,style:{margin:`8px 14px 0`},children:v}),N.jsxs(`div`,{className:`project-workspace`,children:[N.jsx(`div`,{className:`project-bin-col`,children:N.jsx(E_,{projectRef:d.id||d.name,timelinePath:K.path,editorRef:H})}),N.jsx(`div`,{className:`project-editor-col`,children:N.jsx(C_,{ref:H,timelinePath:K.path,timelineId:K.id,timelineName:K.name,projectContext:he,onProjectChanged:Ee,onRevisionChange:e=>_e(K.id,e),onContextChange:de,hideAgent:!0},K.id)}),N.jsx(`div`,{className:`project-agent-col`,children:N.jsx(dn,{timelinePath:K.path,timelineId:K.id,timelineName:K.name,projectContext:he,revision:K.revision,selection:tt?.selection??null,playheadStore:tt?.playheadStore??ue,onTimelineChanged:et})})]}),A&&N.jsx(`div`,{className:`nle-modal-backdrop`,onPointerDown:()=>!R&&j(!1),children:N.jsxs(`div`,{className:`nle-modal project-export-modal`,role:`dialog`,"aria-label":n(`导出时间线`),onPointerDown:e=>e.stopPropagation(),children:[N.jsx(`h3`,{children:n(`导出时间线`)}),N.jsx(`div`,{className:`muted`,style:{fontSize:12},children:n(`勾选要导出的时间线，结果会存入作品库。`)}),N.jsx(`div`,{className:`project-export-list`,children:d.timelines.map(e=>N.jsxs(`label`,{className:`project-export-row`,children:[N.jsx(`input`,{type:`checkbox`,checked:M.includes(e.id),disabled:R,onChange:()=>we(e.id)}),N.jsxs(`span`,{className:`project-export-name`,children:[N.jsx(`strong`,{children:e.name}),N.jsx(`code`,{children:e.id})]}),N.jsxs(`span`,{className:`muted`,style:{fontSize:11},children:[`rev `,e.revision]})]},e.id))}),N.jsxs(`div`,{className:`row`,style:{marginTop:2},children:[N.jsx(`button`,{type:`button`,className:`sm ghost`,disabled:R,onClick:()=>P(M.length===d.timelines.length?[]:d.timelines.map(e=>e.id)),children:M.length===d.timelines.length?n(`取消全选`):n(`全选`)}),N.jsx(`span`,{className:`muted`,style:{fontSize:12},children:n(`已选 {n} 条`,{n:M.length})})]}),N.jsxs(`div`,{className:`settings-grid`,children:[N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:n(`容器`)}),N.jsxs(`select`,{value:te,disabled:R,onChange:e=>ne(e.target.value),children:[N.jsx(`option`,{value:`mp4`,children:`mp4`}),N.jsx(`option`,{value:`webm`,children:`webm`}),N.jsx(`option`,{value:`mp3`,children:`mp3`})]})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:n(`预设`)}),N.jsxs(`select`,{value:I,disabled:R,onChange:e=>L(e.target.value),children:[N.jsx(`option`,{value:`project`,children:`project`}),N.jsx(`option`,{value:`vertical`,children:`vertical`}),N.jsx(`option`,{value:`vertical-lite`,children:`vertical-lite`}),N.jsx(`option`,{value:`square`,children:`square`}),N.jsx(`option`,{value:`landscape`,children:`landscape`})]})]}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:n(`画质`)}),N.jsxs(`select`,{value:re,disabled:R,onChange:e=>ie(e.target.value),children:[N.jsx(`option`,{value:``,children:n(`默认`)}),N.jsx(`option`,{value:`low`,children:`low`}),N.jsx(`option`,{value:`medium`,children:`medium`}),N.jsx(`option`,{value:`high`,children:`high`}),N.jsx(`option`,{value:`very-high`,children:`very-high`})]})]})]}),oe&&N.jsx(`div`,{className:`nle-banner info`,children:oe}),ce.length>0&&N.jsx(`div`,{className:`project-export-results`,children:ce.map(e=>N.jsxs(`div`,{className:`project-export-result ${e.ok?`ok`:`err`}`,children:[N.jsxs(`div`,{className:`row`,style:{justifyContent:`space-between`},children:[N.jsxs(`strong`,{children:[e.name,` `,N.jsx(`code`,{className:`mono`,style:{color:`var(--ink-3)`,fontWeight:400},children:e.timelineId})]}),N.jsx(`span`,{className:`badge ${e.ok?`ok`:`err`}`,children:e.ok?n(`完成`):n(`失败`)})]}),e.ok&&e.result?.asset&&N.jsxs(N.Fragment,{children:[N.jsxs(`div`,{className:`muted`,style:{fontSize:11},children:[e.result.mime,` · `,e.result.bytes??e.result.asset.size,` bytes`,typeof e.result.duration==`number`?` · ${e.result.duration.toFixed(2)}s`:``,` · `,e.result.asset.id]}),N.jsx(nt,{asset:e.result.asset})]}),!e.ok&&N.jsx(`div`,{className:`nle-banner err`,children:e.error})]},e.timelineId))}),N.jsxs(`div`,{className:`row`,style:{justifyContent:`flex-end`,marginTop:4},children:[N.jsx(`button`,{type:`button`,onClick:()=>j(!1),disabled:R,children:n(`关闭`)}),N.jsx(`button`,{type:`button`,className:`primary`,disabled:R||M.length===0,onClick:()=>void Te(),children:R?n(`导出中…`):n(`导出选中（{n}）`,{n:M.length})})]})]})}),w&&N.jsx(`div`,{className:`nle-modal-backdrop`,onPointerDown:()=>!O&&T(null),children:N.jsxs(`div`,{className:`nle-modal`,role:`dialog`,onPointerDown:e=>e.stopPropagation(),children:[N.jsx(`h3`,{children:n(w===`project-rename`?`重命名项目`:w===`new`?`新建时间线`:w===`duplicate`?`复制时间线`:`重命名时间线`)}),N.jsxs(`label`,{className:`field`,children:[N.jsx(`span`,{className:`lab`,children:n(w===`project-rename`?`项目名称`:`名称（可留空，自动命名为 时间线 NN；时间线 ID 由系统生成且不可变）`)}),N.jsx(`input`,{value:E,onChange:e=>D(e.target.value),placeholder:n(w===`project-rename`?`项目名称，例如 我的短剧`:`竖版 9:16 / 第 2 集`),autoFocus:!0,onKeyDown:e=>e.key===`Enter`&&void ye()})]}),N.jsxs(`div`,{className:`row dialog-actions`,children:[N.jsx(`button`,{type:`button`,onClick:()=>T(null),disabled:O,children:n(`取消`)}),N.jsx(`button`,{type:`button`,className:`primary`,disabled:O,onClick:()=>void ye(),children:n(O?`处理中…`:`确定`)})]})]})})]}):N.jsx(`div`,{className:`projects-page`,children:N.jsxs(`div`,{className:`projects-index`,children:[N.jsxs(`div`,{className:`page-head`,children:[N.jsxs(`div`,{children:[N.jsx(`h1`,{className:`page-title`,children:n(`项目`)}),N.jsx(`div`,{className:`page-sub`,children:n(`每个项目都有共享的素材、字体、模板与多条时间线，保存在本地项目库。`)})]}),N.jsx(`div`,{className:`page-actions`,children:N.jsx(`button`,{type:`button`,className:`icon-btn`,onClick:()=>void G(),title:n(`刷新项目列表`),"aria-label":n(`刷新项目列表`),children:N.jsx(B,{name:`refresh`,size:15})})})]}),v&&N.jsx(`div`,{className:`nle-banner err`,children:v}),N.jsxs(`div`,{className:`project-cards`,children:[s.map(e=>N.jsxs(`button`,{type:`button`,className:`project-card`,title:e.root,onClick:()=>void fe(e.name),children:[N.jsx(`span`,{className:`pc-name`,children:e.name}),N.jsx(`span`,{className:`pc-meta`,children:n(`{n} 条时间线`,{n:e.timelines?.length??0})})]},e.id||e.root)),a?N.jsxs(`div`,{className:`project-create-card`,children:[N.jsx(`input`,{autoFocus:!0,value:r,onChange:e=>i(e.target.value),onKeyDown:e=>{e.key===`Enter`&&pe(),e.key===`Escape`&&(o(!1),i(``))},placeholder:n(`项目名称，例如 我的短剧`),"aria-label":n(`项目名称`)}),N.jsxs(`div`,{className:`row`,style:{justifyContent:`flex-end`},children:[N.jsx(`button`,{type:`button`,className:`sm ghost`,onClick:()=>{o(!1),i(``)},children:n(`取消`)}),N.jsx(`button`,{type:`button`,className:`sm primary`,disabled:h,onClick:()=>void pe(),children:n(h?`创建中…`:`创建`)})]})]}):N.jsxs(`button`,{type:`button`,className:`project-card new`,onClick:()=>o(!0),children:[N.jsx(B,{name:`plus`,size:20}),N.jsx(`span`,{children:n(`新建项目`)})]})]}),l&&N.jsx(`div`,{className:`muted`,style:{fontSize:11},children:n(`项目库：{dir}`,{dir:l})})]})})}var r1=[{id:`create`,label:`生成`,icon:`spark`,hint:`生成图像、视频、音频与文本`},{id:`agent`,label:`对话`,icon:`chat`,hint:`和媒体 Agent 一起工作`},{id:`library`,label:`资产`,icon:`grid`,hint:`资产库：明确保留的作品与素材`},{id:`tasks`,label:`任务`,icon:`list`,hint:`任务记录：执行状态、进度与费用`},{id:`projects`,label:`项目`,icon:`film`,hint:`项目时间线与剪辑（可复用资源）`},{id:`settings`,label:`设置`,icon:`sliders`,hint:`供应商、本地模型、工具与存储（资源）`}],i1={create:[`create`,void 0],playground:[`create`,void 0],overview:[`create`,void 0],agent:[`agent`,void 0],library:[`library`,void 0],assets:[`library`,void 0],works:[`library`,void 0],tasks:[`tasks`,void 0],projects:[`projects`,void 0],timeline:[`projects`,void 0],settings:[`settings`,void 0],ops:[`settings`,void 0],tools:[`settings`,`tools`]};function a1(){let[e,t]=location.hash.replace(/^#\/?/,``).split(`/`),n=i1[(e||``).toLowerCase()];if(!n)return[`create`,void 0];let r=t||n[1];return[n[0],r]}var o1=[`auto`,`light`,`dark`],s1={auto:`monitor`,light:`sun`,dark:`moon`},c1={auto:`主题：跟随系统`,light:`主题：浅色`,dark:`主题：深色`};function l1(){try{let e=localStorage.getItem(`vivat.theme`);return e&&o1.includes(e)?e:`auto`}catch{return`auto`}}v.createRoot(document.getElementById(`root`)).render(N.jsx(_.StrictMode,{children:N.jsx(function({children:e}){let[t,n]=_.useState(I);L=t,_.useEffect(()=>{document.documentElement.lang=t===`zh`?`zh-CN`:`en`},[t]);let r=_.useCallback(e=>{L=e,n(e);try{localStorage.setItem(ne,e)}catch{}},[]),i=_.useCallback(()=>{r(L===`zh`?`en`:`zh`)},[r]),a=_.useCallback((e,n)=>{let r=t===`zh`?e:re[e]??e;if(n){for(let e of Object.keys(n))r=r.split(`{`+e+`}`).join(String(n[e]));if(n.n!==void 0){let e=r.split(`|`);e.length===2&&(r=Number(n.n)===1?e[0]:e[1])}}return r},[t]),o=_.useCallback(e=>t===`zh`?e:ie[e]??e,[t]),s=_.useMemo(()=>({lang:t,setLang:r,toggleLang:i,t:a,p:o}),[t,r,i,a,o]);return N.jsx(R.Provider,{value:s,children:e})},{children:N.jsx(function(){let[e,t]=_.useState(a1),[n,r]=e,[i,a]=_.useState(!1),[o,s]=_.useState([]),[c,l]=_.useState(null),[u,d]=_.useState([]),[f,p]=_.useState(l1),{t:m,lang:h,toggleLang:g}=z();_.useEffect(()=>{{let e=f,t=document.documentElement;e===`auto`?t.removeAttribute(`data-theme`):t.setAttribute(`data-theme`,e)}},[f]);let v=()=>{let e=o1[(o1.indexOf(f)+1)%o1.length];p(e);try{localStorage.setItem(`vivat.theme`,e)}catch{}},y=_.useCallback(()=>{x(`/api/assets`).then(e=>s(e.assets||[])).catch(()=>{})},[]);_.useEffect(()=>{y()},[y]),_.useEffect(()=>{x(`/api/status`).then(l).catch(()=>l(null))},[n]),_.useEffect(()=>{let e=()=>t(a1());return window.addEventListener(`hashchange`,e),()=>window.removeEventListener(`hashchange`,e)},[]),_.useEffect(()=>{n!==`projects`&&a(!1)},[n]);let b=_.useCallback((e,n)=>{e!==`projects`&&a(!1),t([e,n]);let r=`#`+e+(n?`/`+n:``);location.hash!==r&&history.replaceState(null,``,r)},[]),S=(e,t)=>{d(n=>[...n,{accept:e,ref:t}]),b(`create`)},C=_.useCallback(()=>d([]),[]),w=n===`projects`&&i,T=n===`agent`||w;return N.jsx(te,{children:N.jsxs(`div`,{className:`app-shell${w?` nle-fullscreen`:``}`,children:[!w&&N.jsxs(`aside`,{className:`app-sidebar`,children:[N.jsxs(`div`,{className:`brand`,children:[N.jsx(`img`,{className:`brand-lockup`,src:`/brand/logo-lockup.svg`,alt:`vivat`}),N.jsx(`img`,{className:`brand-mark`,src:`/brand/logo-mark.svg`,alt:`vivat`})]}),N.jsx(`nav`,{className:`side-nav`,"aria-label":m(`主导航`),children:r1.map(e=>N.jsxs(`button`,{type:`button`,className:n===e.id?`active`:``,onClick:()=>b(e.id),title:m(e.hint),"aria-current":n===e.id?`page`:void 0,children:[N.jsx(B,{name:e.icon}),N.jsx(`span`,{className:`side-nav-label`,children:m(e.label)})]},e.id))}),N.jsxs(`div`,{className:`sidebar-foot`,children:[N.jsx(`span`,{className:`status-dot ${c?`ok`:`err`}`,title:m(c?`本地服务已连接`:`本地服务未连接`)}),N.jsx(`span`,{className:`ver`,title:c?.home||``,children:c?.version?`vivat ${c.version}`:m(`离线`)}),N.jsx(`button`,{type:`button`,className:`icon-btn lang-btn`,onClick:g,title:m(`切换语言`),"aria-label":m(`切换语言`),children:h===`zh`?`EN`:`中文`}),N.jsx(`button`,{type:`button`,className:`icon-btn`,onClick:v,title:m(c1[f]),"aria-label":m(c1[f]),children:N.jsx(B,{name:s1[f],size:15})})]})]}),N.jsx(`main`,{className:`app-main`,children:N.jsxs(`div`,{className:`app-main-inner${T?` flush`:``}`,children:[n===`create`&&N.jsx(tt,{assets:o,refreshAssets:y,pendingRefs:u,consumePendingRefs:C,onGotoSettings:()=>b(`settings`)}),n===`agent`&&N.jsx(ge,{}),(n===`library`||n===`tasks`)&&N.jsx(pt,{assets:o,refreshAssets:y,onUseRef:S,view:n===`tasks`||r===`tasks`?`tasks`:`works`,onView:e=>b(e===`tasks`?`tasks`:`library`)}),n===`projects`&&N.jsx(n1,{onNleChange:a}),n===`settings`&&N.jsx(on,{assets:o,refreshAssets:y,section:r,onSection:e=>b(`settings`,e===`providers`?void 0:e)})]})})]})})},{})})}));