import {useState, useEffect} from "react";
import {invoke} from "@tauri-apps/api/core";
import { open } from '@tauri-apps/plugin-dialog';
import { platform } from '@tauri-apps/plugin-os';
import { listen } from '@tauri-apps/api/event';
import { WebviewWindow } from '@tauri-apps/api/webviewWindow';

import {VideoCameraOutlined, QrcodeOutlined, SwapOutlined, CodeOutlined, ShareAltOutlined, LineChartOutlined, ClockCircleOutlined, FileZipOutlined} from '@ant-design/icons';

import {Layout, Menu, theme} from 'antd';
import {Button, Result, message, Input, Progress} from 'antd';

import QrCodeGenerator from "./QrCodeGenerator";
import CcModelSwitch from "./CcModelSwitch";
import JsonFormatter from "./JsonFormatter";
import FileShare from "./FileShare";
import StatsDisplay from "./StatsDisplay";
import WorldClock from "./WorldClock";
import ZipEncrypt from "./ZipEncrypt";
import "./App.css";

const {Sider, Content} = Layout;
const { TextArea } = Input;

const os = platform();

function FixProgress(props: {hidden: any, percent: any}) {
  if (props.hidden) {
    return <p/>
  }
  return <Progress percent={props.percent} type="circle" />
}

function FixResult(props: { hidden: any; status: any; }) {
  if (props.hidden) {
    return <p/>
  }
  if (props.status) {
    return <Result status="success" title="修复成功"/>
  }
  return <Result status="error" title="修复失败"/>
}

function FixVideoForm() {
  const [progressHidden, setProgressHidden] = useState(true);
  const [progressPercent, setProgressPercent] = useState(0);
  const [resultHidden, setResultHidden] = useState(true);
  const [fixStatus, setFixStatus] = useState(false);
  const [videos, setVideos] = useState('');
  const [messageApi, contextHolder] = message.useMessage();

  const onFixClick = async () => {
    if (videos == undefined || videos.length == 0) {
      messageApi.open({
        type: 'warning',
        content: '请先选择问题视频文件',
      });
      return;
    }
    setProgressHidden(false);
    let videoList = videos.split('\n');
    let progressStep = Math.ceil(100 / videoList.length);
    for (const ele of videoList) {
      let last_slash_idx = ele.lastIndexOf(os === "windows" ? '\\' : '/');
      let video_file_name = ele.substring(last_slash_idx+1, ele.length);
      let fixed_video_file_name = "修复后_" + video_file_name;
      let output = ele.substring(0, last_slash_idx+1) + fixed_video_file_name;
      let status = await invoke("fix_video", {input: ele, output: output});
      if (status !== "success") {
        messageApi.open({
          type: 'warning',
          content: "修复失败：" + ele,
        });
      }
      setProgressPercent((prePercent) => {
        let newPercent = prePercent + progressStep;
        if (newPercent > 100) {
          newPercent = 100;
        }
        return newPercent;
      });
    }
    setProgressHidden(true);
    setFixStatus(true);
    setResultHidden(false);
  };
  const onSelectVideoList = async () => {
    setVideos("");
    const files = await open({
      multiple: true,
      directory: false,
    });
    setFixStatus(false);
    setResultHidden(true);
    setProgressHidden(true);
    if (files == null) {
      messageApi.open({
        type: 'warning',
        content: '请选择问题视频文件',
      });
      return;
    }
    setVideos(files.join('\n'));
  };

  return (
    <>
      {contextHolder}
      <main className="container">
        <TextArea
          value={videos}
          placeholder="点击选择问题视频"
          autoSize={{ minRows: 1, maxRows: 20 }}
          onClick={onSelectVideoList}
        />
          <Button type="primary" size={"large"}
                  style={{marginTop: '20px'}}
                  onClick={onFixClick}>修复</Button>
        <FixProgress hidden={progressHidden} percent={progressPercent}/>
        <FixResult hidden={resultHidden} status={fixStatus}/>
      </main>
    </>
  );
}

function App() {
  const [collapsed, _] = useState(false);
  const {
    token: {colorBgContainer, borderRadiusLG},
  } = theme.useToken();

  useEffect(() => {
    console.log('Setting up show-user-guide listener');
    const unlisten = listen('show-user-guide', async () => {
      console.log('Received show-user-guide event');
      try {
        const existingWindow = await WebviewWindow.getByLabel('guide-window');
        if (existingWindow) {
          console.log('Guide window already exists, focusing');
          await existingWindow.setFocus();
          return;
        }

        console.log('Creating new guide window');
        const webview = new WebviewWindow('guide-window', {
          url: 'guide.html',
          title: '使用指南',
          width: 800,
          height: 600,
          x: 100,
          y: 100,
          center: true,
          resizable: true,
        });

        webview.once('tauri://created', () => {
          console.log('Guide window created successfully');
        });

        webview.once('tauri://error', (e) => {
          console.error('Error creating guide window:', e);
        });
      } catch (error) {
        console.error('Error in show-user-guide handler:', error);
      }
    });
    return () => {
      unlisten.then(fn => fn());
    };
  }, []);

  const menuItems = [
    {
      key: '7',
      icon: <ClockCircleOutlined/>,
      label: '世界时钟',
    },
    {
      key: '3',
      icon: <SwapOutlined/>,
      label: 'CC 模型切换',
    },
    {
      key: '6',
      icon: <LineChartOutlined/>,
      label: 'CC 使用统计',
    },
    {
      key: '5',
      icon: <ShareAltOutlined/>,
      label: '文件分享',
    },
    {
      key: '4',
      icon: <CodeOutlined/>,
      label: 'JSON 格式化',
    },
    {
      key: '8',
      icon: <FileZipOutlined/>,
      label: '压缩加密',
    },
    {
      key: '2',
      icon: <QrcodeOutlined/>,
      label: '二维码生成',
    },
    {
      key: '1',
      icon: <VideoCameraOutlined/>,
      label: '视频修复',
    },
  ];

  const firstMenuKey = menuItems[0].key;
  const [currentMenu, setCurrentMenu] = useState(firstMenuKey);

  return (
    <Layout style={{height: '100vh'}}>
      <Sider style={{background: colorBgContainer, marginTop: 10, marginBottom: 16, borderRadius: borderRadiusLG}} width={160}
             trigger={null} collapsible collapsed={collapsed}>
        <Menu
          selectedKeys={[currentMenu]}
          onClick={(e) => setCurrentMenu(e.key)}
          items={menuItems}
        />
      </Sider>
      <Layout>
        <Content style={{
          margin: '10px 16px 16px 16px',
          padding: 24,
          background: colorBgContainer,
          borderRadius: borderRadiusLG,
          overflow: 'auto',
        }}
        >
          {currentMenu === '8' && <ZipEncrypt/>}
          {currentMenu === '7' && <WorldClock/>}
          {currentMenu === '3' && <CcModelSwitch/>}
          {currentMenu === '6' && <StatsDisplay/>}
          {currentMenu === '5' && <FileShare/>}
          {currentMenu === '4' && <JsonFormatter/>}
          {currentMenu === '2' && <QrCodeGenerator/>}
          {currentMenu === '1' && <FixVideoForm/>}
        </Content>
      </Layout>
    </Layout>
  );
}

export default App;
