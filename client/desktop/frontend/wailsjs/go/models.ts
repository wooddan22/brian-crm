export namespace appshell {
	
	export class Action {
	    ID: string;
	    Label: string;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.Label = source["Label"];
	    }
	}
	export class Diagnostics {
	    APIURL: string;
	    DeviceName: string;
	    AppVersion: string;
	    ConnectionState: string;
	    // Go type: time
	    LastSuccessfulCheck?: any;
	    LastCheckResult: string;
	    LastSanitizedError: string;
	    BackgroundPreference: string;
	
	    static createFrom(source: any = {}) {
	        return new Diagnostics(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.APIURL = source["APIURL"];
	        this.DeviceName = source["DeviceName"];
	        this.AppVersion = source["AppVersion"];
	        this.ConnectionState = source["ConnectionState"];
	        this.LastSuccessfulCheck = this.convertValues(source["LastSuccessfulCheck"], null);
	        this.LastCheckResult = source["LastCheckResult"];
	        this.LastSanitizedError = source["LastSanitizedError"];
	        this.BackgroundPreference = source["BackgroundPreference"];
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

}

export namespace appui {
	
	export class AccessSourceRow {
	    Source: string;
	    State: string;
	    Copy: string[];
	    Actions: string[];
	    AccessibilityLabel: string;
	
	    static createFrom(source: any = {}) {
	        return new AccessSourceRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Source = source["Source"];
	        this.State = source["State"];
	        this.Copy = source["Copy"];
	        this.Actions = source["Actions"];
	        this.AccessibilityLabel = source["AccessibilityLabel"];
	    }
	}
	export class AccessChecklistViewModel {
	    TopLevelStatus: string;
	    Sources: AccessSourceRow[];
	    Diagnostics: string;
	    FallbackInstructions: boolean;
	    RecoverableError: boolean;
	    RestartGuidance: boolean;
	    ChecklistShown: boolean;
	    VisibleUpdateLatency: number;
	    AccessibilityLabels: string[];
	
	    static createFrom(source: any = {}) {
	        return new AccessChecklistViewModel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.TopLevelStatus = source["TopLevelStatus"];
	        this.Sources = this.convertValues(source["Sources"], AccessSourceRow);
	        this.Diagnostics = source["Diagnostics"];
	        this.FallbackInstructions = source["FallbackInstructions"];
	        this.RecoverableError = source["RecoverableError"];
	        this.RestartGuidance = source["RestartGuidance"];
	        this.ChecklistShown = source["ChecklistShown"];
	        this.VisibleUpdateLatency = source["VisibleUpdateLatency"];
	        this.AccessibilityLabels = source["AccessibilityLabels"];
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
	
	export class Field {
	    ID: string;
	    Label: string;
	    Value: string;
	    Secret: boolean;
	    Editable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Field(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.Label = source["Label"];
	        this.Value = source["Value"];
	        this.Secret = source["Secret"];
	        this.Editable = source["Editable"];
	    }
	}
	export class ShellViewModel {
	    Title: string;
	    Fields: Field[];
	    Actions: appshell.Action[];
	    Diagnostics: appshell.Diagnostics;
	    ForbiddenViews: string[];
	
	    static createFrom(source: any = {}) {
	        return new ShellViewModel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Title = source["Title"];
	        this.Fields = this.convertValues(source["Fields"], Field);
	        this.Actions = this.convertValues(source["Actions"], appshell.Action);
	        this.Diagnostics = this.convertValues(source["Diagnostics"], appshell.Diagnostics);
	        this.ForbiddenViews = source["ForbiddenViews"];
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

}

export namespace wailsshell {
	
	export class ManualSyncResult {
	    Visible: boolean;
	    Placeholder: boolean;
	    ScanWork: number;
	    ExtractWork: number;
	    UploadWork: number;
	    ScheduledSyncWork: number;
	
	    static createFrom(source: any = {}) {
	        return new ManualSyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Visible = source["Visible"];
	        this.Placeholder = source["Placeholder"];
	        this.ScanWork = source["ScanWork"];
	        this.ExtractWork = source["ExtractWork"];
	        this.UploadWork = source["UploadWork"];
	        this.ScheduledSyncWork = source["ScheduledSyncWork"];
	    }
	}

}

