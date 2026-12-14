export namespace api {
	
	export class Display {
	    quotaPerUnit: number;
	    quotaDisplayType: string;
	    customCurrencySymbol: string;
	    customCurrencyExchangeRate: number;
	    usdExchangeRate: number;
	
	    static createFrom(source: any = {}) {
	        return new Display(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.quotaPerUnit = source["quotaPerUnit"];
	        this.quotaDisplayType = source["quotaDisplayType"];
	        this.customCurrencySymbol = source["customCurrencySymbol"];
	        this.customCurrencyExchangeRate = source["customCurrencyExchangeRate"];
	        this.usdExchangeRate = source["usdExchangeRate"];
	    }
	}

}

export namespace main {
	
	export class AppInfo {
	    clientId: string;
	    clientName: string;
	    clientShort: string;
	    title: string;
	    server: string;
	    apiBase: string;
	    version: string;
	    display?: api.Display;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clientId = source["clientId"];
	        this.clientName = source["clientName"];
	        this.clientShort = source["clientShort"];
	        this.title = source["title"];
	        this.server = source["server"];
	        this.apiBase = source["apiBase"];
	        this.version = source["version"];
	        this.display = this.convertValues(source["display"], api.Display);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ClientStatus {
	    installed: boolean;
	    exePath: string;
	    running: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ClientStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.exePath = source["exePath"];
	        this.running = source["running"];
	    }
	}
	export class SaveResult {
	    amountUsd: number;
	    balance: number;
	    used: number;
	    amountQuota: number;
	    balanceQuota: number;
	    usedQuota: number;
	    sk: string;
	    models: string[];
	    client: string;
	    clientShort: string;
	    installed: boolean;
	    username: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.amountUsd = source["amountUsd"];
	        this.balance = source["balance"];
	        this.used = source["used"];
	        this.amountQuota = source["amountQuota"];
	        this.balanceQuota = source["balanceQuota"];
	        this.usedQuota = source["usedQuota"];
	        this.sk = source["sk"];
	        this.models = source["models"];
	        this.client = source["client"];
	        this.clientShort = source["clientShort"];
	        this.installed = source["installed"];
	        this.username = source["username"];
	        this.mode = source["mode"];
	    }
	}
	export class SavedAccount {
	    authed: boolean;
	    online: boolean;
	    username: string;
	    balance: number;
	    used: number;
	    balanceQuota: number;
	    usedQuota: number;
	    sk: string;
	    models: string[];
	    updated: string;
	
	    static createFrom(source: any = {}) {
	        return new SavedAccount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authed = source["authed"];
	        this.online = source["online"];
	        this.username = source["username"];
	        this.balance = source["balance"];
	        this.used = source["used"];
	        this.balanceQuota = source["balanceQuota"];
	        this.usedQuota = source["usedQuota"];
	        this.sk = source["sk"];
	        this.models = source["models"];
	        this.updated = source["updated"];
	    }
	}

}

