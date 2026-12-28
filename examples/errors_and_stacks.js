// Checking try/catch/finally, custom Error classes, and stack traces in Goja.

class ValidationError extends Error {
  constructor(message) {
    super(message);
    this.name = "ValidationError";
  }
}

function checkAge(age) {
  if (age < 0) {
    throw new ValidationError(`age cannot be negative: ${age}`);
  }
  return age;
}

try {
  checkAge(-5);
} catch (err) {
  console.log("Caught:", err.name, "-", err.message);
  console.log("Is Error:", err instanceof Error);
  console.log("Stack:\n" + err.stack);
} finally {
  console.log("Finally always runs.");
}
