export namespace main {
	
	export class Attribution {
	    forms: string;
	    definitions: string;
	    license: string;
	    note: string;
	    audio: string;
	
	    static createFrom(source: any = {}) {
	        return new Attribution(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.forms = source["forms"];
	        this.definitions = source["definitions"];
	        this.license = source["license"];
	        this.note = source["note"];
	        this.audio = source["audio"];
	    }
	}
	export class BookInfo {
	    id: string;
	    title: string;
	    total: number;
	    learned: number;
	    due: number;
	    new: number;
	    builtin: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BookInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.total = source["total"];
	        this.learned = source["learned"];
	        this.due = source["due"];
	        this.new = source["new"];
	        this.builtin = source["builtin"];
	    }
	}
	export class DayActivity {
	    day: string;
	    learn: number;
	    review: number;
	
	    static createFrom(source: any = {}) {
	        return new DayActivity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.day = source["day"];
	        this.learn = source["learn"];
	        this.review = source["review"];
	    }
	}
	export class MonthActivity {
	    year: number;
	    month: number;
	    days: DayActivity[];
	
	    static createFrom(source: any = {}) {
	        return new MonthActivity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.year = source["year"];
	        this.month = source["month"];
	        this.days = this.convertValues(source["days"], DayActivity);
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
	export class Question {
	    kind: string;
	    word: string;
	    ipa: string;
	    definition: string;
	    options: string[];
	    answer: string;
	    timeLimitSec: number;
	    aliases: string[];
	    cet6: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Question(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.word = source["word"];
	        this.ipa = source["ipa"];
	        this.definition = source["definition"];
	        this.options = source["options"];
	        this.answer = source["answer"];
	        this.timeLimitSec = source["timeLimitSec"];
	        this.aliases = source["aliases"];
	        this.cet6 = source["cet6"];
	    }
	}
	export class Word {
	    word: string;
	    cet6: boolean;
	    is_derivative: boolean;
	    parent: string;
	    from_cet4: boolean;
	    from_cet6: boolean;
	    ipa: string;
	    definition: string;
	    aliases: string[];
	
	    static createFrom(source: any = {}) {
	        return new Word(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.word = source["word"];
	        this.cet6 = source["cet6"];
	        this.is_derivative = source["is_derivative"];
	        this.parent = source["parent"];
	        this.from_cet4 = source["from_cet4"];
	        this.from_cet6 = source["from_cet6"];
	        this.ipa = source["ipa"];
	        this.definition = source["definition"];
	        this.aliases = source["aliases"];
	    }
	}
	export class Session {
	    mode: string;
	    bookId: string;
	    bookTitle: string;
	    words: Word[];
	    questions: Question[];
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.bookId = source["bookId"];
	        this.bookTitle = source["bookTitle"];
	        this.words = this.convertValues(source["words"], Word);
	        this.questions = this.convertValues(source["questions"], Question);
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
	export class Settings {
	    groupSize: number;
	    activeBook: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.groupSize = source["groupSize"];
	        this.activeBook = source["activeBook"];
	    }
	}
	
	export class WordAudio {
	    available: boolean;
	    url: string;
	    file: string;
	    accent: string;
	    license: string;
	
	    static createFrom(source: any = {}) {
	        return new WordAudio(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.url = source["url"];
	        this.file = source["file"];
	        this.accent = source["accent"];
	        this.license = source["license"];
	    }
	}
	export class WordPage {
	    items: Word[];
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new WordPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Word);
	        this.total = source["total"];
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

