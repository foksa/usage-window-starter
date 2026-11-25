export default {
  scripts: {
    build: ["hutch", "electrobun", "build", "--env=stable"],
    start: ["hutch", "electrobun", "dev"],
  },
  electrobun: {
    version: "2.0.7",
  },
};
