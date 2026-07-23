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

export namespace manualsync {
	
	export class ProgressEvent {
	    Status: string;
	    StreamContext: string;
	    AttemptedCount: number;
	    CreatedCount: number;
	    DuplicateCount: number;
	    InvalidCount: number;
	    QuarantinedCount: number;
	    ErrorCount: number;
	    LatestError: string;
	
	    static createFrom(source: any = {}) {
	        return new ProgressEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Status = source["Status"];
	        this.StreamContext = source["StreamContext"];
	        this.AttemptedCount = source["AttemptedCount"];
	        this.CreatedCount = source["CreatedCount"];
	        this.DuplicateCount = source["DuplicateCount"];
	        this.InvalidCount = source["InvalidCount"];
	        this.QuarantinedCount = source["QuarantinedCount"];
	        this.ErrorCount = source["ErrorCount"];
	        this.LatestError = source["LatestError"];
	    }
	}
	export class StreamSummary {
	    ID: string;
	    AttemptedCount: number;
	
	    static createFrom(source: any = {}) {
	        return new StreamSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.AttemptedCount = source["AttemptedCount"];
	    }
	}
	export class RunSummary {
	    ID: string;
	    // Go type: time
	    StartedAt: any;
	    // Go type: time
	    EndedAt: any;
	    Outcome: string;
	    SourceSummaries: StreamSummary[];
	    AttemptedCount: number;
	    CreatedCount: number;
	    DuplicateCount: number;
	    InvalidCount: number;
	    QuarantinedCount: number;
	    ErrorCount: number;
	    Watermark: string;
	    RetryEligibleCount: number;
	    SanitizedErrors: string[];
	
	    static createFrom(source: any = {}) {
	        return new RunSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.StartedAt = this.convertValues(source["StartedAt"], null);
	        this.EndedAt = this.convertValues(source["EndedAt"], null);
	        this.Outcome = source["Outcome"];
	        this.SourceSummaries = this.convertValues(source["SourceSummaries"], StreamSummary);
	        this.AttemptedCount = source["AttemptedCount"];
	        this.CreatedCount = source["CreatedCount"];
	        this.DuplicateCount = source["DuplicateCount"];
	        this.InvalidCount = source["InvalidCount"];
	        this.QuarantinedCount = source["QuarantinedCount"];
	        this.ErrorCount = source["ErrorCount"];
	        this.Watermark = source["Watermark"];
	        this.RetryEligibleCount = source["RetryEligibleCount"];
	        this.SanitizedErrors = source["SanitizedErrors"];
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
	export class Result {
	    Status: string;
	    Outcome: string;
	    VisibleStatus: string;
	    Progress: ProgressEvent;
	    History: RunSummary;
	    RequiresAction: boolean;
	    Blockers: string[];
	    RecoveryActions: string[];
	    SanitizedDiagnostics: string[];
	    CurrentWatermark: string;
	    RunStarted: boolean;
	    Rejected: boolean;
	    SourceAccessRecoverable: boolean;
	    DeviceUnauthorized: boolean;
	    RetryEligibleWork: string[];
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Status = source["Status"];
	        this.Outcome = source["Outcome"];
	        this.VisibleStatus = source["VisibleStatus"];
	        this.Progress = this.convertValues(source["Progress"], ProgressEvent);
	        this.History = this.convertValues(source["History"], RunSummary);
	        this.RequiresAction = source["RequiresAction"];
	        this.Blockers = source["Blockers"];
	        this.RecoveryActions = source["RecoveryActions"];
	        this.SanitizedDiagnostics = source["SanitizedDiagnostics"];
	        this.CurrentWatermark = source["CurrentWatermark"];
	        this.RunStarted = source["RunStarted"];
	        this.Rejected = source["Rejected"];
	        this.SourceAccessRecoverable = source["SourceAccessRecoverable"];
	        this.DeviceUnauthorized = source["DeviceUnauthorized"];
	        this.RetryEligibleWork = source["RetryEligibleWork"];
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

