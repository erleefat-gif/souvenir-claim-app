
const path = require('path');
const MiniCssExtractPlugin = require('mini-css-extract-plugin');
const TerserPlugin = require('terser-webpack-plugin');
const CssMinimizerPlugin = require('css-minimizer-webpack-plugin');

module.exports = {
  entry: {
    admin: [
      './public/static/admin/dashboard.shared.js',
      './public/static/admin/dashboard.state.js',
      './public/static/admin/dashboard.computed.js',
      './public/static/admin/dashboard.methods.templates.js',
      './public/static/admin/dashboard.methods.core.js',
      './public/static/admin/dashboard.methods.activities.js',
      './public/static/admin/dashboard.methods.routing.js',
      './public/static/admin/dashboard.methods.submissions-analytics.js',
      './public/static/admin/dashboard.methods.users-links-config.js',
      './public/static/admin/dashboard.js'
    ],
    styles: [
      './public/static/css/admin-shell.css',
      './public/static/css/admin-workspace.css',
      './public/static/css/admin-forms.css',
      './public/static/css/admin-overrides.css',
      './public/static/css/admin-motion.css'
    ]
  },
  output: {
    path: path.resolve(__dirname, 'public/static/dist'),
    filename: '[name].bundle.js',
    clean: true
  },
  plugins: [
    new MiniCssExtractPlugin({
      filename: '[name].bundle.css'
    })
  ],
  module: {
    rules: [
      {
        test: /.css$/i,
        use: [
          MiniCssExtractPlugin.loader,
          'css-loader'
        ]
      }
    ]
  },
  optimization: {
    minimize: true,
    minimizer: [
      new TerserPlugin({
        terserOptions: {
          compress: {
            drop_console: true
          }
        }
      }),
      new CssMinimizerPlugin()
    ],
    splitChunks: {
      chunks: 'all',
      cacheGroups: {
        vendors: {
          test: /[\/]node_modules[\/]/,
          name: 'vendors',
          chunks: 'all'
        }
      }
    }
  }
};
