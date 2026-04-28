#!/usr/bin/env node

const fs = require('fs');
const path = require('path');
const { execSync } = require('child_process');

// 检查是否安装了必要的依赖
function checkDependencies() {
  try {
    execSync('npm -v', { stdio: 'ignore' });
  } catch (error) {
    console.error('请先安装Node.js和npm');
    process.exit(1);
  }
}

// 创建package.json文件
function createPackageJson() {
  const packageJson = {
    "name": "souvenir-claim-admin",
    "version": "1.0.0",
    "description": "纪念品申领系统管理后台",
    "scripts": {
      "build": "webpack --mode production",
      "dev": "webpack --mode development --watch"
    },
    "devDependencies": {
      "webpack": "^5.90.3",
      "webpack-cli": "^5.1.4",
      "css-loader": "^7.1.1",
      "style-loader": "^4.0.0",
      "mini-css-extract-plugin": "^2.9.0",
      "terser-webpack-plugin": "^5.3.10",
      "css-minimizer-webpack-plugin": "^7.0.0"
    }
  };

  fs.writeFileSync(path.join(__dirname, '../package.json'), JSON.stringify(packageJson, null, 2));
  console.log('创建了package.json文件');
}

// 创建webpack配置文件
function createWebpackConfig() {
  const webpackConfig = `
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
        test: /\.css$/i,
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
          test: /[\\/]node_modules[\\/]/,
          name: 'vendors',
          chunks: 'all'
        }
      }
    }
  }
};
`;

  fs.writeFileSync(path.join(__dirname, '../web/webpack.config.js'), webpackConfig);
  console.log('创建了webpack.config.js文件');
}

// 安装依赖
function installDependencies() {
  console.log('安装依赖...');
  execSync('npm install', { cwd: path.join(__dirname, '..'), stdio: 'inherit' });
  console.log('依赖安装完成');
}

// 构建前端代码
function buildFrontend() {
  console.log('构建前端代码...');
  execSync('npm run build', { cwd: path.join(__dirname, '..'), stdio: 'inherit' });
  console.log('前端代码构建完成');
}

// 更新admin.html文件
function updateAdminHtml() {
  const adminHtmlPath = path.join(__dirname, '../web/public/admin/admin.html');
  let content = fs.readFileSync(adminHtmlPath, 'utf8');

  // 替换CSS引入
  content = content.replace(/<link href="\/static\/css\/admin-console\.css" rel="stylesheet">/g, '<link href="/static/dist/styles.bundle.css" rel="stylesheet">');
  content = content.replace(/<link href="\/static\/css\/admin-motion\.css" rel="stylesheet">/g, '');

  // 替换JavaScript引入
  content = content.replace(/\s*<script src="\/static\/admin\/admin-partials-loader\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.shared\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.state\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.computed\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.methods\.templates\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.methods\.core\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.methods\.activities\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.methods\.routing\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.methods\.submissions-analytics\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.methods\.users-links-config\.js"><\/script>\s*<script src="\/static\/admin\/dashboard\.js"><\/script>/g, '    <script src="/static/dist/admin.bundle.js"></script>');

  // 添加预加载
  content = content.replace(/<\/head>/, '    <link rel="preload" href="/static/dist/admin.bundle.js" as="script">\n    <link rel="preload" href="/static/dist/styles.bundle.css" as="style">\n  </head>');

  fs.writeFileSync(adminHtmlPath, content);
  console.log('更新了admin.html文件');
}

// 主函数
function main() {
  checkDependencies();
  createPackageJson();
  createWebpackConfig();
  installDependencies();
  buildFrontend();
  updateAdminHtml();
  console.log('前端优化完成！');
}

main();
