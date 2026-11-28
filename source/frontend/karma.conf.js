// Karma configuration file
// Adds ChromeHeadlessNoSandbox custom launcher for environments that restrict sandboxing
// Falls back to FirefoxHeadless when Chrome is not available

module.exports = function (config) {
  config.set({
    frameworks: ['jasmine'],
    browsers: ['FirefoxHeadless'],
    plugins: [
      require('karma-jasmine'),
      require('karma-chrome-launcher'),
      require('karma-firefox-launcher'),
      require('karma-jasmine-html-reporter'),
      require('karma-coverage'),
    ],
    customLaunchers: {
      ChromeHeadlessNoSandbox: {
        base: 'ChromeHeadless',
        flags: ['--no-sandbox', '--disable-setuid-sandbox'],
      },
    },
  });
};
