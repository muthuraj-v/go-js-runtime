// Quick tour of modern JS language features running in pure Go (Goja).

class Animal {
  constructor(name) {
    this.name = name;
  }
  speak() {
    return `${this.name} makes a noise.`;
  }
}

class Dog extends Animal {
  speak() {
    return `${this.name} barks!`;
  }
}

const dog = new Dog("Bolt");
console.log("Class:", dog.speak());

const greet = (who = "world") => `Hello, ${who}!`;
console.log("Default arrow:", greet(), "|", greet("Goja"));

const user = { id: 1, profile: { handle: "muthuraj-v" } };
const { profile: { handle } } = user;
console.log("Destructuring:", handle);
console.log("Optional chaining:", user.profile?.handle, "|", user.settings?.theme ?? "light");

const merge = (...parts) => [...parts];
console.log("Spread/rest:", merge("go", "js", "runtime"));

const unique = new Set([1, 2, 2, 3, 3, 3]);
console.log("Set size:", unique.size);

const scores = new Map([["go", 10], ["js", 9]]);
console.log("Map lookup:", scores.get("go"), scores.get("js"));

const tag = Symbol("secret");
const box = { visible: true, [tag]: 42 };
console.log("Symbol value:", box[tag], "| keys:", Object.keys(box));
