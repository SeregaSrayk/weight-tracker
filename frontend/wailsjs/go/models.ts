export namespace app {
	
	export class TreadmillBLEDevice {
	    address: string;
	    name: string;
	    rssi: number;
	
	    static createFrom(source: any = {}) {
	        return new TreadmillBLEDevice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.name = source["name"];
	        this.rssi = source["rssi"];
	    }
	}
	export class TreadmillBLESnapshot {
	    state: string;
	    deviceAddress: string;
	    hasData: boolean;
	    instantSpeed: number;
	    totalDistance: number;
	    elapsedSeconds: number;
	    recording: boolean;
	    sessionId: number;
	    sessionSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new TreadmillBLESnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.deviceAddress = source["deviceAddress"];
	        this.hasData = source["hasData"];
	        this.instantSpeed = source["instantSpeed"];
	        this.totalDistance = source["totalDistance"];
	        this.elapsedSeconds = source["elapsedSeconds"];
	        this.recording = source["recording"];
	        this.sessionId = source["sessionId"];
	        this.sessionSeconds = source["sessionSeconds"];
	    }
	}

}

export namespace models {
	
	export class AppPaths {
	    appDataDir: string;
	    photosDir: string;
	    dbPath: string;
	
	    static createFrom(source: any = {}) {
	        return new AppPaths(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.appDataDir = source["appDataDir"];
	        this.photosDir = source["photosDir"];
	        this.dbPath = source["dbPath"];
	    }
	}
	export class DailyLog {
	    date: number;
	    calories: number;
	    treadmillSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new DailyLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.calories = source["calories"];
	        this.treadmillSeconds = source["treadmillSeconds"];
	    }
	}
	export class FolderSyncResult {
	    added: number;
	    skipped: number;
	    failed: number;
	    files: string[];
	    lastScan: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new FolderSyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.files = source["files"];
	        this.lastScan = source["lastScan"];
	        this.error = source["error"];
	    }
	}
	export class Goal {
	    startWeight: number;
	    targetWeight: number;
	    startDate: number;
	    targetDate: number;
	    hasGoal: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Goal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startWeight = source["startWeight"];
	        this.targetWeight = source["targetWeight"];
	        this.startDate = source["startDate"];
	        this.targetDate = source["targetDate"];
	        this.hasGoal = source["hasGoal"];
	    }
	}
	export class GoalInput {
	    startWeight: number;
	    targetWeight: number;
	    startDate: number;
	    targetDate: number;
	
	    static createFrom(source: any = {}) {
	        return new GoalInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startWeight = source["startWeight"];
	        this.targetWeight = source["targetWeight"];
	        this.startDate = source["startDate"];
	        this.targetDate = source["targetDate"];
	    }
	}
	export class Measurement {
	    id: number;
	    date: number;
	    weight: number;
	    note: string;
	    photoPaths: string[];
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Measurement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.date = source["date"];
	        this.weight = source["weight"];
	        this.note = source["note"];
	        this.photoPaths = source["photoPaths"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class MeasurementInput {
	    date: number;
	    weight: number;
	    note: string;
	    photoPaths: string[];
	
	    static createFrom(source: any = {}) {
	        return new MeasurementInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.weight = source["weight"];
	        this.note = source["note"];
	        this.photoPaths = source["photoPaths"];
	    }
	}
	export class Settings {
	    theme: string;
	    reminderDays: number;
	    lastReminderAt: number;
	    backupDir: string;
	    autoBackupDays: number;
	    lastBackupAt: number;
	    autostart: boolean;
	    closeToTray: boolean;
	    sex: string;
	    heightCm: number;
	    birthYear: number;
	    syncFolder: string;
	    syncEnabled: boolean;
	    syncIntervalSeconds: number;
	    lastFolderSyncAt: number;
	    treadmillTrackingMode: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.reminderDays = source["reminderDays"];
	        this.lastReminderAt = source["lastReminderAt"];
	        this.backupDir = source["backupDir"];
	        this.autoBackupDays = source["autoBackupDays"];
	        this.lastBackupAt = source["lastBackupAt"];
	        this.autostart = source["autostart"];
	        this.closeToTray = source["closeToTray"];
	        this.sex = source["sex"];
	        this.heightCm = source["heightCm"];
	        this.birthYear = source["birthYear"];
	        this.syncFolder = source["syncFolder"];
	        this.syncEnabled = source["syncEnabled"];
	        this.syncIntervalSeconds = source["syncIntervalSeconds"];
	        this.lastFolderSyncAt = source["lastFolderSyncAt"];
	        this.treadmillTrackingMode = source["treadmillTrackingMode"];
	    }
	}
	export class TreadmillSession {
	    id: number;
	    date: number;
	    startAt: number;
	    endAt: number;
	    seconds: number;
	    speedKmh: number;
	    distanceM: number;
	    active: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TreadmillSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.date = source["date"];
	        this.startAt = source["startAt"];
	        this.endAt = source["endAt"];
	        this.seconds = source["seconds"];
	        this.speedKmh = source["speedKmh"];
	        this.distanceM = source["distanceM"];
	        this.active = source["active"];
	    }
	}

}

export namespace options {
	
	export class SecondInstanceData {
	    Args: string[];
	    WorkingDirectory: string;
	
	    static createFrom(source: any = {}) {
	        return new SecondInstanceData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Args = source["Args"];
	        this.WorkingDirectory = source["WorkingDirectory"];
	    }
	}

}

